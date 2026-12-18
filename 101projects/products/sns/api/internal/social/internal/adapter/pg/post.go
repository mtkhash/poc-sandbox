package pg

import (
	"context"
	"encoding/json"
	"errors"

	"sns-api/internal/shared/datakey"
	"sns-api/internal/social/internal/core/post"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Post は、post.Posts を満たす。Reads は、読み取りを replica と primary のどちらで読むかを決める（day58。reads.go）。nil なら Pool で読む。
// 書く前の確かめ（Author・Like の中の SELECT）は Pool のまま（replica の古い行で、消えた投稿にいいねできてしまうので）
type Post struct {
	Pool  *pgxpool.Pool
	Reads *Reads
	// Keys は、本文・表示名の暗号化の鍵（day60 ステップ3）。nil なら平文の列に書く
	Keys *datakey.Keyring
}

// read は、viewer の読み取り f を、Reads が選んだ接続で行う。replica で失敗したら primary で読み直す（day58 ステップ5）
func (p *Post) read(ctx context.Context, viewer *uuid.UUID, f func(ctx context.Context, db *pgxpool.Pool) error) error {
	if p.Reads == nil {
		return f(ctx, p.Pool)
	}
	return p.Reads.Do(ctx, viewer, f)
}

// postSelect は、投稿に書いた人・いいねの数・自分がいいねしたか・添えた画像（day55）を添える（$1 は見ている人）
const postSelect = `
	SELECT p.id, p.author_id, p.body, p.body_enc, p.created_at, u.name, u.display_name, u.display_name_enc,
	  (SELECT count(*) FROM likes l WHERE l.post_id = p.id),
	  COALESCE(EXISTS (SELECT 1 FROM likes l WHERE l.post_id = p.id AND l.user_id = $1), false),
	  (SELECT COALESCE(json_agg(json_build_object('id', up.id, 'owner', up.owner_id, 'ct', up.content_type, 'w', up.width, 'h', up.height) ORDER BY pm.position), '[]')
	     FROM post_media pm JOIN uploads up ON up.id = pm.upload_id WHERE pm.post_id = p.id)
	FROM posts p JOIN users u ON u.id = p.author_id`

// sealedPost は、暗号の列を開く前の投稿（day60 ステップ3）
type sealedPost struct {
	post.Post
	author         uuid.UUID
	body, dn       *string
	bodyEnc, dnEnc []byte
}

func scanPost(row pgx.Row) (sealedPost, error) {
	var sp sealedPost
	p := &sp.Post
	var media []byte
	err := row.Scan(&p.ID, &sp.author, &sp.body, &sp.bodyEnc, &p.CreatedAt, &p.Author.Name, &sp.dn, &sp.dnEnc, &p.Likes.Count, &p.Likes.ByMe, &media)
	if errors.Is(err, pgx.ErrNoRows) {
		return sealedPost{}, post.ErrNotFound
	}
	if err != nil {
		return sealedPost{}, err
	}
	var ms []struct {
		ID    uuid.UUID `json:"id"`
		Owner uuid.UUID `json:"owner"`
		CT    string    `json:"ct"`
		W, H  int
	}
	if err := json.Unmarshal(media, &ms); err != nil {
		return sealedPost{}, err
	}
	p.Media = make([]post.Media, 0, len(ms))
	for _, m := range ms {
		p.Media = append(p.Media, post.Media{ID: m.ID, Owner: m.Owner, ContentType: m.CT, Width: m.W, Height: m.H})
	}
	p.CreatedAt = p.CreatedAt.UTC()
	return sp, nil
}

// openPosts は、書いた人の鍵をまとめて1回引いて、本文と表示名を開く（day60 ステップ3）。
// 鍵がない（退会して消した）時は、置き換えの文にする。行を出さない形にしないのは、件数・ページの区切りを SQL のままにするため
func openPosts(ctx context.Context, keys *datakey.Keyring, sps []sealedPost) ([]post.Post, error) {
	ids := make([]uuid.UUID, 0, len(sps))
	for _, sp := range sps {
		if sp.bodyEnc != nil || sp.dnEnc != nil {
			ids = append(ids, sp.author)
		}
	}
	set := datakey.Set{}
	if len(ids) > 0 {
		var err error
		if set, err = keys.Get(ctx, ids...); err != nil {
			return nil, err
		}
	}
	out := make([]post.Post, len(sps))
	for i, sp := range sps {
		out[i] = sp.Post
		out[i].Body = set.Text(sp.author, fieldBody, sp.body, sp.bodyEnc, goneBody)
		out[i].Author.DisplayName = set.Text(sp.author, fieldDisplayName, sp.dn, sp.dnEnc, goneName)
	}
	return out, nil
}

// collectPosts は、collectPosts(ctx, keys)(db.Query(…)) の形で使う（Query の2つの戻り値をそのまま受ける）
func collectPosts(ctx context.Context, keys *datakey.Keyring) func(pgx.Rows, error) ([]post.Post, error) {
	return func(rows pgx.Rows, err error) ([]post.Post, error) {
		if err != nil {
			return nil, err
		}
		sps, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (sealedPost, error) { return scanPost(r) })
		if err != nil {
			return nil, err
		}
		return openPosts(ctx, keys, sps)
	}
}

func (p *Post) Create(ctx context.Context, author uuid.UUID, body string, media []uuid.UUID, mod post.Moderation, req post.Request) (post.Post, error) {
	var id uuid.UUID
	categories := mod.Categories
	if categories == nil {
		categories = []string{}
	}
	// 鍵があれば、本文は暗号の列にだけ書く（day60 ステップ3）。posts の CHECK（1〜280 文字・空白だけの禁止）は平文の列にしか
	// 書けないので、暗号化した行は、アプリ（openapi.yaml の検証）だけが守る
	var plain *string = &body
	var enc []byte
	if p.Keys != nil {
		var err error
		if enc, err = p.Keys.Seal(ctx, author, fieldBody, body); err != nil {
			return post.Post{}, err
		}
		plain = nil
	}
	err := pgx.BeginFunc(ctx, p.Pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			WITH p AS (INSERT INTO posts (author_id, body, body_enc) VALUES ($1, $2, $7) RETURNING id),
			  m AS (INSERT INTO moderations (post_id, verdict, categories, reason, model) SELECT id, $3, $4, $5, $6 FROM p)
			SELECT id FROM p`, author, plain, mod.Verdict, categories, mod.Reason, mod.Model, enc).Scan(&id); err != nil {
			return err
		}
		// 鍵は投稿と同じトランザクションで残す（day81 ステップ4）。同じ鍵の行を書きかけの別のトランザクションがあれば、
		// その確定を待ってから DO NOTHING になる。その時は、ここで書いた投稿を戻して、先の投稿を返す
		if req.Key != "" {
			tag, err := tx.Exec(ctx, `INSERT INTO post_requests (author_id, key, fingerprint, post_id) VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`,
				author, req.Key, req.Fingerprint, id)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return errReplayed
			}
		}
		if len(media) == 0 {
			return nil
		}
		return attach(ctx, tx, id, author, media)
	})
	if errors.Is(err, errReplayed) {
		// 先の確定を見るには、新しい文（新しいスナップショット）で読む。同じ文の中だと、待つ前のスナップショットのままで見えない
		first, fp, err := p.ByRequest(ctx, author, req.Key)
		if err != nil {
			return post.Post{}, err
		}
		if string(fp) != string(req.Fingerprint) {
			return post.Post{}, post.ErrKeyReused
		}
		return first, nil
	}
	if err != nil {
		return post.Post{}, err
	}
	p.Reads.Wrote(ctx, author)
	// 応答のための読み直しは、書いた primary で読む。replica で読むと、確定の直後なのでほぼ毎回まだなく、
	// 書けているのに 500 を返していた（day58 ステップ2。200 回中 199 回）
	return getPost(ctx, p.Pool, p.Keys, &author, id)
}

var errReplayed = errors.New("replayed")

// ByRequest は、author が key で作った投稿と、その時の中身のハッシュ（day81 ステップ4）。書いた本人が読むので primary で読む
func (p *Post) ByRequest(ctx context.Context, author uuid.UUID, key string) (post.Post, []byte, error) {
	var id uuid.UUID
	var fp []byte
	err := p.Pool.QueryRow(ctx, `SELECT post_id, fingerprint FROM post_requests WHERE author_id = $1 AND key = $2`, author, key).Scan(&id, &fp)
	if errors.Is(err, pgx.ErrNoRows) {
		return post.Post{}, nil, post.ErrNotFound
	}
	if err != nil {
		return post.Post{}, nil, err
	}
	got, err := getPost(ctx, p.Pool, p.Keys, &author, id)
	return got, fp, err
}

// attach は、画像を投稿に結ぶ（day55 ステップ5）。uploads の行を ready → attached にしてから post_media に入れる。
// 行を書き換えるので、同じ画像を同時に付けようとした2つ目と、消すと決める処理（Sweep）は、1つ目が終わるまで待つ。
// 待った後の2つ目は state = 'ready' に当たらないので ErrMediaUnusable。もう付いている物（attached）も ready ではないので同じ
func attach(ctx context.Context, tx pgx.Tx, postID, author uuid.UUID, media []uuid.UUID) error {
	tag, err := tx.Exec(ctx, `UPDATE uploads SET state = 'attached' WHERE id = ANY($1) AND owner_id = $2 AND state = 'ready'`, media, author)
	if err != nil {
		return err
	}
	if int(tag.RowsAffected()) != len(media) {
		// 付いているかだけは、自分の画像なら教える（409）。他人の画像は、ない時と同じ 400
		var inUse bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM uploads WHERE id = ANY($1) AND owner_id = $2 AND state = 'attached')`, media, author).Scan(&inUse); err != nil {
			return err
		}
		if inUse {
			return post.ErrMediaInUse
		}
		return post.ErrMediaUnusable
	}
	_, err = tx.Exec(ctx, `INSERT INTO post_media (post_id, position, upload_id) SELECT $1, n - 1, id FROM unnest($2::uuid[]) WITH ORDINALITY AS t(id, n)`, postID, media)
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" { // 一意の制約。上の UPDATE で止まるので、ここに来るのは表を直に書き換えた時だけ
		return post.ErrMediaInUse
	}
	return err
}

// Get は、見ている人に見える投稿だけを返す。見えなければ、ない時と同じ ErrNotFound
func (p *Post) Get(ctx context.Context, viewer *uuid.UUID, id uuid.UUID) (post.Post, error) {
	var out post.Post
	err := p.read(ctx, viewer, func(ctx context.Context, db *pgxpool.Pool) (err error) {
		out, err = getPost(ctx, db, p.Keys, viewer, id)
		return err
	})
	return out, err
}

func getPost(ctx context.Context, db *pgxpool.Pool, keys *datakey.Keyring, viewer *uuid.UUID, id uuid.UUID) (post.Post, error) {
	sp, err := scanPost(db.QueryRow(ctx, postSelect+` WHERE p.id = $2 AND `+canSeeSQL+` AND `+shownSQL, viewer, id))
	if err != nil {
		return post.Post{}, err
	}
	ps, err := openPosts(ctx, keys, []sealedPost{sp})
	if err != nil {
		return post.Post{}, err
	}
	return ps[0], nil
}

func (p *Post) Author(ctx context.Context, viewer *uuid.UUID, id uuid.UUID) (uuid.UUID, error) {
	var author uuid.UUID
	err := p.Pool.QueryRow(ctx, `SELECT u.id FROM posts p JOIN users u ON u.id = p.author_id WHERE p.id = $2 AND `+canSeeSQL+` AND `+shownSQL, viewer, id).Scan(&author)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, post.ErrNotFound
	}
	return author, err
}

// Delete は、投稿を消す。添えた画像は deleting にしておき、ストレージからは次に回った時に消す（day55 ステップ5。
// post_media の行は CASCADE で消えるが、ストレージの物は DB からは消せない）
func (p *Post) Delete(ctx context.Context, id uuid.UUID) error {
	_, err := p.Pool.Exec(ctx, `
		WITH m AS (UPDATE uploads SET state = 'deleting' WHERE id IN (SELECT upload_id FROM post_media WHERE post_id = $1))
		DELETE FROM posts WHERE id = $1`, id)
	return err
}

// Like は、見える投稿にだけできる（見えない投稿の id を知っていても ErrNotFound）。書いた人と、いいねが変わったかを返す
func (p *Post) Like(ctx context.Context, viewer, id uuid.UUID, on bool) (post.LikeResult, error) {
	var r post.LikeResult
	err := p.Pool.QueryRow(ctx, `SELECT u.id, u.name FROM posts p JOIN users u ON u.id = p.author_id WHERE p.id = $2 AND `+canSeeSQL+` AND `+shownSQL, viewer, id).Scan(&r.AuthorID, &r.Author)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, post.ErrNotFound
	}
	if err != nil {
		return r, err
	}
	q := `INSERT INTO likes (user_id, post_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`
	if !on {
		q = `DELETE FROM likes WHERE user_id = $1 AND post_id = $2`
	}
	tag, err := p.Pool.Exec(ctx, q, viewer, id)
	r.Changed = tag.RowsAffected() == 1
	if r.Changed {
		p.Reads.Wrote(ctx, viewer)
	}
	return r, err
}

// Timeline は、自分とフォロー（承認済み）している人の投稿を新しい順に。before（前のページの最後の id）より古いものだけ。
// フォローしている = 承認済みなので、鍵アカウントでも見える（canSeeSQL を重ねなくても同じ結果になる）
func (p *Post) Timeline(ctx context.Context, viewer uuid.UUID, limit int, before *uuid.UUID) ([]post.Post, error) {
	var out []post.Post
	err := p.read(ctx, &viewer, func(ctx context.Context, db *pgxpool.Pool) (err error) {
		out, err = collectPosts(ctx, p.Keys)(db.Query(ctx, postSelect+`
		WHERE (p.author_id = $1 OR p.author_id IN (
		  SELECT followee_id FROM follows WHERE follower_id = $1 AND status = 'accepted'))
		  AND ($2::uuid IS NULL OR p.id < $2) AND `+shownSQL+`
		ORDER BY p.id DESC LIMIT $3`, viewer, before, limit+1))
		return err
	})
	return out, err
}

func (p *Post) UserPosts(ctx context.Context, viewer *uuid.UUID, author uuid.UUID, limit int, before *uuid.UUID) ([]post.Post, error) {
	var out []post.Post
	err := p.read(ctx, viewer, func(ctx context.Context, db *pgxpool.Pool) (err error) {
		out, err = collectPosts(ctx, p.Keys)(db.Query(ctx, postSelect+`
		WHERE p.author_id = $2 AND ($3::uuid IS NULL OR p.id < $3) AND `+shownSQL+`
		ORDER BY p.id DESC LIMIT $4`, viewer, author, before, limit+1))
		return err
	})
	return out, err
}

func (p *Post) Visibility(ctx context.Context, viewer *uuid.UUID, name string) (uuid.UUID, bool, error) {
	var id uuid.UUID
	var canSee bool
	err := p.read(ctx, viewer, func(ctx context.Context, db *pgxpool.Pool) error {
		err := db.QueryRow(ctx, `SELECT u.id, COALESCE(`+canSeeSQL+`, false) FROM users u WHERE u.name = $2`, viewer, name).Scan(&id, &canSee)
		if errors.Is(err, pgx.ErrNoRows) {
			return post.ErrNotFound
		}
		return err
	})
	if errors.Is(err, post.ErrNotFound) {
		return uuid.Nil, false, post.ErrNotFound
	}
	return id, canSee, err
}

// Entries は、タイムラインと同じ絞り込みで、投稿の列だけを返す
func (p *Post) Entries(ctx context.Context, viewer uuid.UUID, limit int, before *uuid.UUID) ([]post.Entry, error) {
	var out []post.Entry
	err := p.read(ctx, &viewer, func(ctx context.Context, db *pgxpool.Pool) error {
		rows, err := db.Query(ctx, `
		SELECT p.id, p.author_id, p.body, p.body_enc, p.created_at FROM posts p
		WHERE (p.author_id = $1 OR p.author_id IN (
		  SELECT followee_id FROM follows WHERE follower_id = $1 AND status = 'accepted'))
		  AND ($2::uuid IS NULL OR p.id < $2) AND `+shownSQL+`
		ORDER BY p.id DESC LIMIT $3`, viewer, before, limit+1)
		if err != nil {
			return err
		}
		type sealed struct {
			e    post.Entry
			body *string
			enc  []byte
		}
		ss, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (sealed, error) {
			var s sealed
			err := r.Scan(&s.e.ID, &s.e.AuthorID, &s.body, &s.enc, &s.e.CreatedAt)
			s.e.CreatedAt = s.e.CreatedAt.UTC()
			return s, err
		})
		if err != nil {
			return err
		}
		ids := make([]uuid.UUID, len(ss))
		for i, s := range ss {
			ids[i] = s.e.AuthorID
		}
		set, err := p.Keys.Get(ctx, ids...)
		if err != nil {
			return err
		}
		out = make([]post.Entry, len(ss))
		for i, s := range ss {
			out[i] = s.e
			out[i].Body = set.Text(s.e.AuthorID, fieldBody, s.body, s.enc, goneBody)
		}
		return nil
	})
	return out, err
}

// LikeParts は、見ている人に見える投稿だけ、いいねの数と自分がいいねしたかを返す
func (p *Post) LikeParts(ctx context.Context, viewer *uuid.UUID, ids []uuid.UUID) ([]post.LikePart, error) {
	var out []post.LikePart
	err := p.read(ctx, viewer, func(ctx context.Context, db *pgxpool.Pool) error {
		rows, err := db.Query(ctx, `
		SELECT p.id,
		  (SELECT count(*) FROM likes l WHERE l.post_id = p.id),
		  COALESCE(EXISTS (SELECT 1 FROM likes l WHERE l.post_id = p.id AND l.user_id = $1), false)
		FROM posts p JOIN users u ON u.id = p.author_id
		WHERE p.id = ANY($2) AND `+canSeeSQL+` AND `+shownSQL, viewer, ids)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (post.LikePart, error) {
			var l post.LikePart
			return l, r.Scan(&l.PostID, &l.Count, &l.ByMe)
		})
		return err
	})
	return out, err
}
