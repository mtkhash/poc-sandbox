package main

import (
	"context"
	"errors"
	"strings"
	"time"

	"sns-api/oapi"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	errNotFound       = errors.New("not found")
	errNameTaken      = errors.New("name taken")
	errEmailTaken     = errors.New("email taken") // day31。登録で「使われています」と返すと、そのメールの人がいると分かる（確かめのメールを送る形にすれば隠せる）
	errRefreshInvalid = errors.New("refresh token invalid")
)

// store は PostgreSQL に保存する。テーブルは db/migrations/ の SQL で作る。
type store struct {
	pool *pgxpool.Pool
}

// canSeeSQL は「見ている人（$1。ログインしていなければ NULL）が、u の投稿を読めるか」。
// 見える範囲の決まりはここだけに書き、タイムライン・その人の投稿・投稿1つ・いいねで同じものを使う。
// $1 が NULL だと u.id = $1 も EXISTS の中も NULL・false になり、鍵アカウントは見えない
const canSeeSQL = `(NOT u.is_private OR u.id = $1 OR EXISTS (
	SELECT 1 FROM follows f WHERE f.follower_id = $1 AND f.followee_id = u.id AND f.status = 'accepted'))`

// ---- 利用者 ----

const meColumns = `id, name, display_name, bio, is_private, created_at`

func scanMe(row pgx.Row, extra ...any) (oapi.Me, error) {
	var u oapi.Me
	err := row.Scan(append([]any{&u.Id, &u.Name, &u.DisplayName, &u.Bio, &u.IsPrivate, &u.CreatedAt}, extra...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return oapi.Me{}, errNotFound
	}
	u.CreatedAt = u.CreatedAt.UTC()
	return u, err
}

func (s *store) createUser(ctx context.Context, in oapi.UserCreate, passwordHash string) (oapi.Me, error) {
	u, err := scanMe(s.pool.QueryRow(ctx,
		`INSERT INTO users (name, display_name, password_hash, email) VALUES ($1, $2, $3, $4) RETURNING `+meColumns,
		in.Name, in.DisplayName, passwordHash, in.Email))
	if isUnique(err, "users_name_key") {
		return oapi.Me{}, errNameTaken
	}
	if isUnique(err, "users_email") {
		return oapi.Me{}, errEmailTaken
	}
	return u, err
}

func (s *store) userByName(ctx context.Context, name string) (oapi.Me, string, error) {
	var hash string
	u, err := scanMe(s.pool.QueryRow(ctx, `SELECT `+meColumns+`, COALESCE(password_hash, '') FROM users WHERE name = $1`, name), &hash)
	return u, hash, err
}

func (s *store) meByID(ctx context.Context, id uuid.UUID) (oapi.Me, error) {
	return scanMe(s.pool.QueryRow(ctx, `SELECT `+meColumns+` FROM users WHERE id = $1`, id))
}

// updateMe は、送られた項目だけを直す。鍵を外した時は、承認待ちのフォローを全部承認する（同じトランザクションで）
func (s *store) updateMe(ctx context.Context, id uuid.UUID, in oapi.MeUpdate) (oapi.Me, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return oapi.Me{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	u, err := scanMe(tx.QueryRow(ctx,
		`UPDATE users SET display_name = COALESCE($2, display_name), bio = COALESCE($3, bio), is_private = COALESCE($4, is_private)
		 WHERE id = $1 RETURNING `+meColumns, id, in.DisplayName, in.Bio, in.IsPrivate))
	if err != nil {
		return oapi.Me{}, err
	}
	if !u.IsPrivate {
		if _, err := tx.Exec(ctx, `UPDATE follows SET status = 'accepted' WHERE followee_id = $1 AND status = 'pending'`, id); err != nil {
			return oapi.Me{}, err
		}
	}
	return u, tx.Commit(ctx)
}

// userRef は、名前から id と鍵の有無を引く（フォロー・投稿の一覧の前に）
func (s *store) userRef(ctx context.Context, name string) (uuid.UUID, bool, error) {
	var id uuid.UUID
	var private bool
	err := s.pool.QueryRow(ctx, `SELECT id, is_private FROM users WHERE name = $1`, name).Scan(&id, &private)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, errNotFound
	}
	return id, private, err
}

// profile は、プロフィールと数、見ている人（viewer。nil ならログインしていない）が投稿を読めるか、お互いのフォローの状態
func (s *store) profile(ctx context.Context, viewer *uuid.UUID, name string) (oapi.Profile, error) {
	var p oapi.Profile
	var id uuid.UUID
	var following, followedBy string
	err := s.pool.QueryRow(ctx, `
		SELECT u.id, u.name, u.display_name, u.bio, u.is_private,
		  (SELECT count(*) FROM follows WHERE followee_id = u.id AND status = 'accepted'),
		  (SELECT count(*) FROM follows WHERE follower_id = u.id AND status = 'accepted'),
		  (SELECT count(*) FROM posts WHERE author_id = u.id),
		  COALESCE(`+canSeeSQL+`, false),
		  COALESCE((SELECT status FROM follows WHERE follower_id = $1 AND followee_id = u.id), 'none'),
		  COALESCE((SELECT status FROM follows WHERE follower_id = u.id AND followee_id = $1), 'none')
		FROM users u WHERE u.name = $2`, viewer, name).Scan(
		&id, &p.Name, &p.DisplayName, &p.Bio, &p.IsPrivate, &p.FollowerCount, &p.FollowingCount, &p.PostCount,
		&p.CanSeePosts, &following, &followedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return oapi.Profile{}, errNotFound
	}
	if err != nil {
		return oapi.Profile{}, err
	}
	if viewer != nil && *viewer != id {
		p.Viewer = &oapi.ViewerRelation{Following: oapi.FollowStatus(following), FollowedBy: oapi.FollowStatus(followedBy)}
	}
	return p, nil
}

// ---- フォロー ----

// follow は、鍵アカウントなら pending、そうでなければ accepted で入れる。もうあれば今の状態を返す
func (s *store) follow(ctx context.Context, follower, followee uuid.UUID, private bool) (oapi.FollowStatus, error) {
	status := oapi.Accepted
	if private {
		status = oapi.Pending
	}
	var got string
	err := s.pool.QueryRow(ctx, `
		WITH ins AS (
		  INSERT INTO follows (follower_id, followee_id, status) VALUES ($1, $2, $3)
		  ON CONFLICT DO NOTHING RETURNING status)
		SELECT status FROM ins UNION ALL SELECT status FROM follows WHERE follower_id = $1 AND followee_id = $2
		LIMIT 1`, follower, followee, status).Scan(&got)
	return oapi.FollowStatus(got), err
}

func (s *store) unfollow(ctx context.Context, follower, followee uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM follows WHERE follower_id = $1 AND followee_id = $2`, follower, followee)
	return err
}

func (s *store) followRequests(ctx context.Context, me uuid.UUID) ([]oapi.UserSummary, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT u.name, u.display_name FROM follows f JOIN users u ON u.id = f.follower_id
		WHERE f.followee_id = $1 AND f.status = 'pending' ORDER BY f.created_at`, me)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (oapi.UserSummary, error) {
		var u oapi.UserSummary
		return u, r.Scan(&u.Name, &u.DisplayName)
	})
}

// answerRequest は、承認待ちを承認（approve）するか消す（断る）。承認待ちがなければ errNotFound
func (s *store) answerRequest(ctx context.Context, me uuid.UUID, name string, approve bool) error {
	q := `DELETE FROM follows f USING users u WHERE u.name = $2 AND f.follower_id = u.id AND f.followee_id = $1 AND f.status = 'pending'`
	if approve {
		q = `UPDATE follows f SET status = 'accepted' FROM users u WHERE u.name = $2 AND f.follower_id = u.id AND f.followee_id = $1 AND f.status = 'pending'`
	}
	tag, err := s.pool.Exec(ctx, q, me, name)
	if err == nil && tag.RowsAffected() == 0 {
		return errNotFound
	}
	return err
}

// ---- 投稿 ----

// postSelect は、投稿に書いた人・いいねの数・自分がいいねしたかを添える（$1 は見ている人）
const postSelect = `
	SELECT p.id, p.body, p.created_at, u.name, u.display_name,
	  (SELECT count(*) FROM likes l WHERE l.post_id = p.id),
	  COALESCE(EXISTS (SELECT 1 FROM likes l WHERE l.post_id = p.id AND l.user_id = $1), false)
	FROM posts p JOIN users u ON u.id = p.author_id`

func scanPost(row pgx.Row) (oapi.Post, error) {
	var p oapi.Post
	err := row.Scan(&p.Id, &p.Body, &p.CreatedAt, &p.Author.Name, &p.Author.DisplayName, &p.Likes.Count, &p.Likes.ByMe)
	if errors.Is(err, pgx.ErrNoRows) {
		return oapi.Post{}, errNotFound
	}
	p.CreatedAt = p.CreatedAt.UTC()
	return p, err
}

func collectPosts(rows pgx.Rows, err error) ([]oapi.Post, error) {
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (oapi.Post, error) { return scanPost(r) })
}

// moderationRecord は、投稿の判定の結果（day28）。verdict は ok・review・unchecked
type moderationRecord struct {
	verdict    string
	categories []oapi.ModerationCategories
	reason     string
	model      string
}

// createPost は、投稿と判定の結果を1つの文で入れる（判定のない投稿を残さない）
func (s *store) createPost(ctx context.Context, author uuid.UUID, body string, mod moderationRecord) (oapi.Post, error) {
	var id uuid.UUID
	categories := make([]string, len(mod.categories))
	for i, c := range mod.categories {
		categories[i] = string(c)
	}
	if err := s.pool.QueryRow(ctx, `
		WITH p AS (INSERT INTO posts (author_id, body) VALUES ($1, $2) RETURNING id),
		  m AS (INSERT INTO moderations (post_id, verdict, categories, reason, model) SELECT id, $3, $4, $5, $6 FROM p)
		SELECT id FROM p`, author, body, mod.verdict, categories, mod.reason, mod.model).Scan(&id); err != nil {
		return oapi.Post{}, err
	}
	return s.getPost(ctx, &author, id)
}

// getPost は、見ている人に見える投稿だけを返す。見えなければ、ない時と同じ errNotFound
func (s *store) getPost(ctx context.Context, viewer *uuid.UUID, id uuid.UUID) (oapi.Post, error) {
	return scanPost(s.pool.QueryRow(ctx, postSelect+` WHERE p.id = $2 AND `+canSeeSQL, viewer, id))
}

func (s *store) postAuthor(ctx context.Context, viewer *uuid.UUID, id uuid.UUID) (uuid.UUID, error) {
	var author uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT u.id FROM posts p JOIN users u ON u.id = p.author_id WHERE p.id = $2 AND `+canSeeSQL, viewer, id).Scan(&author)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, errNotFound
	}
	return author, err
}

func (s *store) deletePost(ctx context.Context, id uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM posts WHERE id = $1`, id)
	return err
}

// like は、見える投稿にだけいいねできる（見えない投稿の id を知っていても 404）。書いた人の名前を返す（作り置きを消す札に使う）
func (s *store) like(ctx context.Context, viewer uuid.UUID, post uuid.UUID, on bool) (string, error) {
	var author string
	err := s.pool.QueryRow(ctx, `SELECT u.name FROM posts p JOIN users u ON u.id = p.author_id WHERE p.id = $2 AND `+canSeeSQL, viewer, post).Scan(&author)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errNotFound
	}
	if err != nil {
		return "", err
	}
	q := `INSERT INTO likes (user_id, post_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`
	if !on {
		q = `DELETE FROM likes WHERE user_id = $1 AND post_id = $2`
	}
	_, err = s.pool.Exec(ctx, q, viewer, post)
	return author, err
}

// timeline は、自分とフォロー（承認済み）している人の投稿を新しい順に。before（前のページの最後の id）より古いものだけ。
// フォローしている = 承認済みなので、鍵アカウントでも見える（canSeeSQL を重ねなくても同じ結果になる）
func (s *store) timeline(ctx context.Context, viewer uuid.UUID, limit int, before *uuid.UUID) ([]oapi.Post, error) {
	return collectPosts(s.pool.Query(ctx, postSelect+`
		WHERE (p.author_id = $1 OR p.author_id IN (
		  SELECT followee_id FROM follows WHERE follower_id = $1 AND status = 'accepted'))
		  AND ($2::uuid IS NULL OR p.id < $2)
		ORDER BY p.id DESC LIMIT $3`, viewer, before, limit+1))
}

func (s *store) userPosts(ctx context.Context, viewer *uuid.UUID, author uuid.UUID, limit int, before *uuid.UUID) ([]oapi.Post, error) {
	return collectPosts(s.pool.Query(ctx, postSelect+`
		WHERE p.author_id = $2 AND ($3::uuid IS NULL OR p.id < $3)
		ORDER BY p.id DESC LIMIT $4`, viewer, author, before, limit+1))
}

// searchPosts は、見ている人に見える投稿を、本文に含まれる語で探す（day28 の要約の道具）。
// AI に渡す道具も、ほかの操作と同じ canSeeSQL を通す。モデルが何を頼んでも、見えない投稿は返らない
func (s *store) searchPosts(ctx context.Context, viewer uuid.UUID, query, author string, limit int) ([]oapi.Post, error) {
	like := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(query)
	return collectPosts(s.pool.Query(ctx, postSelect+`
		WHERE `+canSeeSQL+` AND p.body ILIKE '%' || $2 || '%' AND ($3 = '' OR u.name = $3)
		ORDER BY p.id DESC LIMIT $4`, viewer, like, author, limit))
}

// ---- リフレッシュトークン（day23 と同じ） ----

func (s *store) createRefresh(ctx context.Context, tokenHash []byte, userID, family uuid.UUID, expires time.Time) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO refresh_tokens (token_hash, user_id, family, expires_at) VALUES ($1, $2, $3, $4)`,
		tokenHash, userID, family, expires)
	return err
}

// rotateRefresh は、古いトークンを使用済みにして新しいものを入れる。使用済みのものがもう一度来たら、盗まれたとみなして鎖ごと止める
func (s *store) rotateRefresh(ctx context.Context, oldHash, newHash []byte, expires time.Time) (oapi.Me, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return oapi.Me{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var userID, family uuid.UUID
	var used, revoked, expired bool
	err = tx.QueryRow(ctx,
		`SELECT user_id, family, used_at IS NOT NULL, revoked_at IS NOT NULL, expires_at <= now()
		 FROM refresh_tokens WHERE token_hash = $1 FOR UPDATE`, oldHash).Scan(&userID, &family, &used, &revoked, &expired)
	if errors.Is(err, pgx.ErrNoRows) {
		return oapi.Me{}, errRefreshInvalid
	}
	if err != nil {
		return oapi.Me{}, err
	}
	if used && !revoked {
		if _, err := tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = now() WHERE family = $1 AND revoked_at IS NULL`, family); err != nil {
			return oapi.Me{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return oapi.Me{}, err
		}
		return oapi.Me{}, errRefreshInvalid
	}
	if used || revoked || expired {
		return oapi.Me{}, errRefreshInvalid
	}
	if _, err := tx.Exec(ctx, `UPDATE refresh_tokens SET used_at = now() WHERE token_hash = $1`, oldHash); err != nil {
		return oapi.Me{}, err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO refresh_tokens (token_hash, user_id, family, expires_at) VALUES ($1, $2, $3, $4)`,
		newHash, userID, family, expires); err != nil {
		return oapi.Me{}, err
	}
	u, err := scanMe(tx.QueryRow(ctx, `SELECT `+meColumns+` FROM users WHERE id = $1`, userID))
	if err != nil {
		return oapi.Me{}, err
	}
	return u, tx.Commit(ctx)
}

func (s *store) revokeRefresh(ctx context.Context, tokenHash []byte) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = now()
		 WHERE family = (SELECT family FROM refresh_tokens WHERE token_hash = $1) AND revoked_at IS NULL`, tokenHash)
	return err
}

// ---- 外の IdP とのひも付け（day29） ----

// userByIdentity は、Google のアカウント（sub）にひも付いた利用者。メールでは引かない（ステップ3）
func (s *store) userByIdentity(ctx context.Context, provider, subject string) (oapi.Me, error) {
	return scanMe(s.pool.QueryRow(ctx,
		`SELECT `+meColumns+` FROM users WHERE id = (SELECT user_id FROM identities WHERE provider = $1 AND subject = $2)`,
		provider, subject))
}

var (
	errIdentityTaken = errors.New("identity taken")       // その Google のアカウントは、もう別の人にひも付いている
	errHasIdentity   = errors.New("already has identity") // 自分にはもう別の Google のアカウントがひも付いている
	errLastLogin     = errors.New("last login method")    // 外すとログインの手段がなくなる
)

// createUserWithIdentity は、パスワードなしの利用者と、ひも付けを1つのトランザクションで作る
func (s *store) createUserWithIdentity(ctx context.Context, provider, subject, name, displayName, email string, emailVerified bool) (oapi.Me, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return oapi.Me{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	u, err := scanMe(tx.QueryRow(ctx,
		`INSERT INTO users (name, display_name) VALUES ($1, $2) RETURNING `+meColumns, name, displayName))
	if isUnique(err, "users_name_key") {
		return oapi.Me{}, errNameTaken
	}
	if err != nil {
		return oapi.Me{}, err
	}
	_, err = tx.Exec(ctx,
		`INSERT INTO identities (provider, subject, user_id, email, email_verified) VALUES ($1, $2, $3, NULLIF($4, ''), $5)`,
		provider, subject, u.Id, email, emailVerified)
	if isUnique(err, "identities_pkey") {
		return oapi.Me{}, errIdentityTaken // 同じ Google のアカウントで、別の画面から先に登録された
	}
	if err != nil {
		return oapi.Me{}, err
	}
	return u, tx.Commit(ctx)
}

// linkIdentity は、ログインしている人に Google のアカウントをひも付ける。同じひも付けがもうあれば何もしない
func (s *store) linkIdentity(ctx context.Context, userID uuid.UUID, provider, subject, email string, emailVerified bool) error {
	var owner uuid.UUID
	err := s.pool.QueryRow(ctx,
		`INSERT INTO identities (provider, subject, user_id, email, email_verified) VALUES ($1, $2, $3, NULLIF($4, ''), $5)
		 ON CONFLICT (provider, subject) DO UPDATE SET provider = EXCLUDED.provider
		 RETURNING user_id`, provider, subject, userID, email, emailVerified).Scan(&owner)
	if isUnique(err, "identities_user_id_provider_key") {
		return errHasIdentity
	}
	if err != nil {
		return err
	}
	if owner != userID {
		return errIdentityTaken
	}
	return nil
}

// unlinkIdentity は、ひも付けを外す。パスワードがなく、これが最後のログインの手段なら断る
func (s *store) unlinkIdentity(ctx context.Context, userID uuid.UUID, provider string) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM identities WHERE user_id = $1 AND provider = $2
		 AND (EXISTS (SELECT 1 FROM users WHERE id = $1 AND password_hash IS NOT NULL)
		      OR EXISTS (SELECT 1 FROM identities WHERE user_id = $1 AND provider <> $2))`, userID, provider)
	if err != nil || tag.RowsAffected() > 0 {
		return err
	}
	var linked bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM identities WHERE user_id = $1 AND provider = $2)`, userID, provider).Scan(&linked); err != nil {
		return err
	}
	if linked {
		return errLastLogin
	}
	return nil
}

func (s *store) identities(ctx context.Context, userID uuid.UUID) (oapi.Identities, error) {
	out := oapi.Identities{Identities: []oapi.Identity{}}
	if err := s.pool.QueryRow(ctx, `SELECT password_hash IS NOT NULL FROM users WHERE id = $1`, userID).Scan(&out.HasPassword); err != nil {
		return out, err
	}
	rows, err := s.pool.Query(ctx, `SELECT provider, email, created_at FROM identities WHERE user_id = $1 ORDER BY created_at`, userID)
	if err != nil {
		return out, err
	}
	out.Identities, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (oapi.Identity, error) {
		var i oapi.Identity
		err := r.Scan(&i.Provider, &i.Email, &i.CreatedAt)
		i.CreatedAt = i.CreatedAt.UTC()
		return i, err
	})
	return out, err
}

func isUnique(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == constraint
}
