// Package store は day14 の DB（posts・comments）を読み書きする（day71 ステップ2）。
// 返すのは生成した protobuf の型そのもの（day14 は oapi の型、day70 は gqlgen の model だった）。
package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	boardv1 "github.com/mtkhash/poc-sandbox/day071/api/gen/board/v1"
)

var (
	ErrNotFound = errors.New("not found")
	// DB の CHECK 制約で止まった（検証を通らずに来た値）
	ErrInvalid = errors.New("invalid")
)

type Store struct{ Pool *pgxpool.Pool }

const postCols = `p.id::text, p.title, p.body, p.author_name, p.created_at, p.updated_at,
  (SELECT count(*) FROM comments c WHERE c.post_id = p.id)::int`

func scanPost(r pgx.Row) (*boardv1.Post, error) {
	var p boardv1.Post
	var ct, ut time.Time
	if err := r.Scan(&p.Id, &p.Title, &p.Body, &p.AuthorName, &ct, &ut, &p.CommentCount); err != nil {
		return nil, err
	}
	p.CreateTime, p.UpdateTime = timestamppb.New(ct), timestamppb.New(ut)
	return &p, nil
}

const commentCols = `id::text, post_id::text, body, author_name, created_at`

func scanComment(r pgx.Row) (*boardv1.Comment, error) {
	var c boardv1.Comment
	var ct time.Time
	if err := r.Scan(&c.Id, &c.PostId, &c.Body, &c.AuthorName, &ct); err != nil {
		return nil, err
	}
	c.CreateTime = timestamppb.New(ct)
	return &c, nil
}

func mapErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) && (pe.Code == "23514" || pe.Code == "22P02") {
		return errors.Join(ErrInvalid, err)
	}
	return err
}

// ListPosts は新しい順に size 件。cursor は前のページの最後の id（UUIDv7 は時刻順なので、そのまま使える）
func (s *Store) ListPosts(ctx context.Context, size int, cursor string) ([]*boardv1.Post, string, error) {
	q := `SELECT ` + postCols + ` FROM posts p WHERE ($1 = '' OR p.id < $1::uuid) ORDER BY p.id DESC LIMIT $2`
	rows, err := s.Pool.Query(ctx, q, cursor, size+1)
	if err != nil {
		return nil, "", mapErr(err)
	}
	ps, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*boardv1.Post, error) { return scanPost(r) })
	if err != nil {
		return nil, "", mapErr(err)
	}
	next := ""
	if len(ps) > size {
		ps = ps[:size]
		next = ps[size-1].Id
	}
	return ps, next, nil
}

func (s *Store) GetPost(ctx context.Context, id string) (*boardv1.Post, error) {
	p, err := scanPost(s.Pool.QueryRow(ctx, `SELECT `+postCols+` FROM posts p WHERE p.id = $1::uuid`, id))
	return p, mapErr(err)
}

func (s *Store) CreatePost(ctx context.Context, title, body, author string) (*boardv1.Post, error) {
	var id string
	if err := s.Pool.QueryRow(ctx, `INSERT INTO posts (title, body, author_name) VALUES ($1, $2, $3) RETURNING id::text`,
		title, body, author).Scan(&id); err != nil {
		return nil, mapErr(err)
	}
	return s.GetPost(ctx, id)
}

// UpdatePost は送られた欄（nil でないもの）だけ変える
func (s *Store) UpdatePost(ctx context.Context, id string, title, body *string) (*boardv1.Post, error) {
	tag, err := s.Pool.Exec(ctx, `UPDATE posts SET title = COALESCE($2, title), body = COALESCE($3, body), updated_at = now() WHERE id = $1::uuid`,
		id, title, body)
	if err != nil {
		return nil, mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return s.GetPost(ctx, id)
}

func (s *Store) DeletePost(ctx context.Context, id string) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM posts WHERE id = $1::uuid`, id)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ListComments は古い順に size 件。投稿がなければ ErrNotFound
func (s *Store) ListComments(ctx context.Context, postID string, size int, cursor string) ([]*boardv1.Comment, string, error) {
	var ok bool
	if err := s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM posts WHERE id = $1::uuid)`, postID).Scan(&ok); err != nil {
		return nil, "", mapErr(err)
	}
	if !ok {
		return nil, "", ErrNotFound
	}
	rows, err := s.Pool.Query(ctx, `SELECT `+commentCols+` FROM comments WHERE post_id = $1::uuid AND ($2 = '' OR id > $2::uuid) ORDER BY id LIMIT $3`,
		postID, cursor, size+1)
	if err != nil {
		return nil, "", mapErr(err)
	}
	cs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*boardv1.Comment, error) { return scanComment(r) })
	if err != nil {
		return nil, "", mapErr(err)
	}
	next := ""
	if len(cs) > size {
		cs = cs[:size]
		next = cs[size-1].Id
	}
	return cs, next, nil
}

func (s *Store) CreateComment(ctx context.Context, postID, body, author string) (*boardv1.Comment, error) {
	c, err := scanComment(s.Pool.QueryRow(ctx, `INSERT INTO comments (post_id, body, author_name)
SELECT $1::uuid, $2, $3 WHERE EXISTS (SELECT 1 FROM posts WHERE id = $1::uuid) RETURNING `+commentCols, postID, body, author))
	return c, mapErr(err)
}

func (s *Store) DeleteComment(ctx context.Context, postID, id string) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM comments WHERE id = $2::uuid AND post_id = $1::uuid`, postID, id)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// PostsAfter は afterID より後に作られた投稿を古い順に（WatchPosts の出し直し用。day71 ステップ3）
func (s *Store) PostsAfter(ctx context.Context, afterID string, limit int) ([]*boardv1.Post, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+postCols+` FROM posts p WHERE p.id > $1::uuid ORDER BY p.id LIMIT $2`, afterID, limit)
	if err != nil {
		return nil, mapErr(err)
	}
	ps, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*boardv1.Post, error) { return scanPost(r) })
	return ps, mapErr(err)
}
