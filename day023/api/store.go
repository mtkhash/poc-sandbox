package main

import (
	"context"
	"errors"
	"time"

	"board-api/oapi"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// errNotFound は、投稿・コメントがない時。ハンドラーが404にする
var errNotFound = errors.New("not found")

// errNameTaken は、登録しようとした名前がもう使われている時。ハンドラーが409にする
var errNameTaken = errors.New("name taken")

// errRefreshInvalid は、リフレッシュトークンが知らない・期限切れ・使えなくした・使い回された時。ハンドラーが401にする
var errRefreshInvalid = errors.New("refresh token invalid")

// store はPostgreSQLに保存する。テーブルは db/migrations/ のSQLで作る。
type store struct {
	pool *pgxpool.Pool
}

// ---- 利用者 ----

const userColumns = `id, name, role, created_at`

func scanUser(row pgx.Row, extra ...any) (oapi.User, error) {
	var u oapi.User
	var role string
	err := row.Scan(append([]any{&u.Id, &u.Name, &role, &u.CreatedAt}, extra...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return oapi.User{}, errNotFound
	}
	u.Role = oapi.UserRole(role)
	u.CreatedAt = u.CreatedAt.UTC()
	return u, err
}

func (s *store) createUser(ctx context.Context, name, passwordHash string) (oapi.User, error) {
	u, err := scanUser(s.pool.QueryRow(ctx,
		`INSERT INTO users (name, password_hash) VALUES ($1, $2) RETURNING `+userColumns, name, passwordHash))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" { // unique_violation
		return oapi.User{}, errNameTaken
	}
	return u, err
}

// userByName は、ログインの照合のために、ハッシュも一緒に返す（GitHub だけの人は空）
func (s *store) userByName(ctx context.Context, name string) (oapi.User, string, error) {
	var hash *string
	u, err := scanUser(s.pool.QueryRow(ctx,
		`SELECT `+userColumns+`, password_hash FROM users WHERE name = $1`, name), &hash)
	if hash == nil {
		return u, "", err
	}
	return u, *hash, err
}

func (s *store) userByID(ctx context.Context, id uuid.UUID) (oapi.User, error) {
	return scanUser(s.pool.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, id))
}

func (s *store) userByGitHub(ctx context.Context, githubID int64) (oapi.User, error) {
	return scanUser(s.pool.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE github_id = $1`, githubID))
}

// createGitHubUser は、GitHub で初めてログインした人を作る（パスワードはなし）。
// 名前は GitHub の login（最大39文字）を30文字で切り、使われていれば末尾に -gh を付ける
func (s *store) createGitHubUser(ctx context.Context, login string, githubID int64) (oapi.User, error) {
	name := login
	for _, suffix := range []string{"", "-gh"} {
		n := name
		if len(n)+len(suffix) > 30 {
			n = n[:30-len(suffix)]
		}
		u, err := scanUser(s.pool.QueryRow(ctx,
			`INSERT INTO users (name, github_id) VALUES ($1, $2) RETURNING `+userColumns, n+suffix, githubID))
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "users_name_key" {
			continue
		}
		return u, err
	}
	return oapi.User{}, errNameTaken
}

// ---- セッション ----

func (s *store) createSession(ctx context.Context, tokenHash []byte, userID uuid.UUID, expires time.Time) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`, tokenHash, userID, expires)
	return err
}

// sessionUser は、期限内のセッションの利用者を返す。役割（role）はリクエストのたびに users から読む
func (s *store) sessionUser(ctx context.Context, tokenHash []byte) (oapi.User, error) {
	return scanUser(s.pool.QueryRow(ctx,
		`SELECT u.id, u.name, u.role, u.created_at FROM sessions s JOIN users u ON u.id = s.user_id
		 WHERE s.token_hash = $1 AND s.expires_at > now()`, tokenHash))
}

func (s *store) deleteSession(ctx context.Context, tokenHash []byte) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash)
	return err
}

// ---- リフレッシュトークン ----

func (s *store) createRefresh(ctx context.Context, tokenHash []byte, userID, family uuid.UUID, expires time.Time) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO refresh_tokens (token_hash, user_id, family, expires_at) VALUES ($1, $2, $3, $4)`,
		tokenHash, userID, family, expires)
	return err
}

// rotateRefresh は、リフレッシュトークンを1回だけ使えるものとして消費し、同じ鎖（family）に新しいトークンを足す。
// 使い終わったトークンがもう一度来たら、盗まれて誰かが先に使ったとみなし、鎖ごと使えなくする（使い回しの検出）
func (s *store) rotateRefresh(ctx context.Context, oldHash, newHash []byte, expires time.Time) (oapi.User, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return oapi.User{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var userID, family uuid.UUID
	var used, revoked bool
	var expired bool
	err = tx.QueryRow(ctx,
		`SELECT user_id, family, used_at IS NOT NULL, revoked_at IS NOT NULL, expires_at <= now()
		 FROM refresh_tokens WHERE token_hash = $1 FOR UPDATE`, oldHash).Scan(&userID, &family, &used, &revoked, &expired)
	if errors.Is(err, pgx.ErrNoRows) {
		return oapi.User{}, errRefreshInvalid
	}
	if err != nil {
		return oapi.User{}, err
	}
	if used && !revoked {
		if _, err := tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = now() WHERE family = $1 AND revoked_at IS NULL`, family); err != nil {
			return oapi.User{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return oapi.User{}, err
		}
		return oapi.User{}, errRefreshInvalid
	}
	if used || revoked || expired {
		return oapi.User{}, errRefreshInvalid
	}
	if _, err := tx.Exec(ctx, `UPDATE refresh_tokens SET used_at = now() WHERE token_hash = $1`, oldHash); err != nil {
		return oapi.User{}, err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO refresh_tokens (token_hash, user_id, family, expires_at) VALUES ($1, $2, $3, $4)`,
		newHash, userID, family, expires); err != nil {
		return oapi.User{}, err
	}
	// 新しいアクセストークンに入れる役割は、ここで users から読み直す（JWT の中の役割が新しくなるのは、この時だけ）
	u, err := scanUser(tx.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, userID))
	if err != nil {
		return oapi.User{}, err
	}
	return u, tx.Commit(ctx)
}

// revokeRefresh は、そのトークンの鎖ごと使えなくする（ログアウト）。知らないトークンでもエラーにしない
func (s *store) revokeRefresh(ctx context.Context, tokenHash []byte) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = now()
		 WHERE family = (SELECT family FROM refresh_tokens WHERE token_hash = $1) AND revoked_at IS NULL`, tokenHash)
	return err
}

// ---- 投稿 ----

// commentCount はコメントの数。書いた人の名前は users から引く（名前を変えても投稿に古い名前が残らない）
const postColumns = `p.id, p.title, p.body, p.author_id, u.name,
	(SELECT count(*) FROM comments c WHERE c.post_id = p.id) AS comment_count,
	p.created_at, p.updated_at`

const postFrom = ` FROM posts p JOIN users u ON u.id = p.author_id`

func scanPost(row pgx.Row) (oapi.Post, error) {
	var p oapi.Post
	err := row.Scan(&p.Id, &p.Title, &p.Body, &p.AuthorId, &p.AuthorName, &p.CommentCount, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return oapi.Post{}, errNotFound
	}
	p.CreatedAt, p.UpdatedAt = p.CreatedAt.UTC(), p.UpdatedAt.UTC()
	return p, err
}

func (s *store) listPosts(ctx context.Context, limit int, after *uuid.UUID) ([]oapi.Post, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+postColumns+postFrom+` WHERE $1::uuid IS NULL OR p.id < $1 ORDER BY p.id DESC LIMIT $2`,
		after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	posts := []oapi.Post{}
	for rows.Next() {
		p, err := scanPost(rows)
		if err != nil {
			return nil, err
		}
		posts = append(posts, p)
	}
	return posts, rows.Err()
}

func (s *store) createPost(ctx context.Context, authorID uuid.UUID, in oapi.PostCreate) (oapi.Post, error) {
	var id uuid.UUID
	if err := s.pool.QueryRow(ctx,
		`INSERT INTO posts (title, body, author_id) VALUES ($1, $2, $3) RETURNING id`,
		in.Title, in.Body, authorID).Scan(&id); err != nil {
		return oapi.Post{}, err
	}
	return s.getPost(ctx, id)
}

func (s *store) getPost(ctx context.Context, id uuid.UUID) (oapi.Post, error) {
	return scanPost(s.pool.QueryRow(ctx, `SELECT `+postColumns+postFrom+` WHERE p.id = $1`, id))
}

// postAuthor は、認可（持ち主か）のために書いた人だけを返す
func (s *store) postAuthor(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	var author uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT author_id FROM posts WHERE id = $1`, id).Scan(&author)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, errNotFound
	}
	return author, err
}

// updatePost は送られたフィールドだけを変える（nil は COALESCE で元の値のまま）
func (s *store) updatePost(ctx context.Context, id uuid.UUID, in oapi.PostUpdate) (oapi.Post, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE posts SET title = COALESCE($2, title), body = COALESCE($3, body), updated_at = now() WHERE id = $1`,
		id, in.Title, in.Body)
	if err != nil {
		return oapi.Post{}, err
	}
	if tag.RowsAffected() == 0 {
		return oapi.Post{}, errNotFound
	}
	return s.getPost(ctx, id)
}

func (s *store) deletePost(ctx context.Context, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM posts WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNotFound
	}
	return nil
}

// ---- コメント ----

const commentColumns = `c.id, c.post_id, c.body, c.author_id, u.name, c.created_at`
const commentFrom = ` FROM comments c JOIN users u ON u.id = c.author_id`

func scanComment(row pgx.Row) (oapi.Comment, error) {
	var c oapi.Comment
	err := row.Scan(&c.Id, &c.PostId, &c.Body, &c.AuthorId, &c.AuthorName, &c.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return oapi.Comment{}, errNotFound
	}
	c.CreatedAt = c.CreatedAt.UTC()
	return c, err
}

// listComments は古い順に limit 件まで。投稿がなければ errNotFound（コメントが0件の時と区別する）
func (s *store) listComments(ctx context.Context, postID uuid.UUID, limit int, after *uuid.UUID) ([]oapi.Comment, error) {
	var exists bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM posts WHERE id = $1)`, postID).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, errNotFound
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+commentColumns+commentFrom+`
		 WHERE c.post_id = $1 AND ($2::uuid IS NULL OR c.id > $2) ORDER BY c.id LIMIT $3`,
		postID, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	comments := []oapi.Comment{}
	for rows.Next() {
		c, err := scanComment(rows)
		if err != nil {
			return nil, err
		}
		comments = append(comments, c)
	}
	return comments, rows.Err()
}

func (s *store) createComment(ctx context.Context, postID, authorID uuid.UUID, in oapi.CommentCreate) (oapi.Comment, error) {
	var id uuid.UUID
	err := s.pool.QueryRow(ctx,
		`INSERT INTO comments (post_id, body, author_id) VALUES ($1, $2, $3) RETURNING id`,
		postID, in.Body, authorID).Scan(&id)
	// 23503 = foreign_key_violation（親の投稿がない）。入れてみて外部キーに任せる（day14 と同じ）
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return oapi.Comment{}, errNotFound
	}
	if err != nil {
		return oapi.Comment{}, err
	}
	return scanComment(s.pool.QueryRow(ctx, `SELECT `+commentColumns+commentFrom+` WHERE c.id = $1`, id))
}

// commentAuthor は、認可のために書いた人だけを返す。post_id も条件に入れる（別の投稿のURLで消せないように。day14 と同じ）
func (s *store) commentAuthor(ctx context.Context, postID, commentID uuid.UUID) (uuid.UUID, error) {
	var author uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT author_id FROM comments WHERE id = $1 AND post_id = $2`, commentID, postID).Scan(&author)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, errNotFound
	}
	return author, err
}

func (s *store) deleteComment(ctx context.Context, postID, commentID uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM comments WHERE id = $1 AND post_id = $2`, commentID, postID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNotFound
	}
	return nil
}
