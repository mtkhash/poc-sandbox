// Package store は day14 と同じテーブル（posts・comments）を読み書きする。
package store

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mtkhash/poc-sandbox/day070/api/graph/model"
)

type Store struct{ Pool *pgxpool.Pool }

const postCols = `id, title, body, author_name, created_at, updated_at`
const commentCols = `id, post_id, body, author_name, created_at`

func scanPost(r pgx.Row) (*model.Post, error) {
	var p model.Post
	err := r.Scan(&p.ID, &p.Title, &p.Body, &p.AuthorName, &p.CreatedAt, &p.UpdatedAt)
	return &p, err
}

func scanComment(r pgx.Row) (*model.Comment, error) {
	var c model.Comment
	err := r.Scan(&c.ID, &c.PostID, &c.Body, &c.AuthorName, &c.CreatedAt)
	return &c, err
}

// ListPosts は新しい順に first 件。first+1 件取って、あれば次のページがある（day14 と同じ）
func (s *Store) ListPosts(ctx context.Context, first int, after *uuid.UUID) ([]*model.Post, bool, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+postCols+` FROM posts WHERE ($2::uuid IS NULL OR id < $2) ORDER BY id DESC LIMIT $1`, first+1, after)
	if err != nil {
		return nil, false, err
	}
	ps, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*model.Post, error) { return scanPost(r) })
	if err != nil {
		return nil, false, err
	}
	if len(ps) > first {
		return ps[:first], true, nil
	}
	return ps, false, nil
}

// GetPost は1件。なければ nil
func (s *Store) GetPost(ctx context.Context, id uuid.UUID) (*model.Post, error) {
	p, err := scanPost(s.Pool.QueryRow(ctx, `SELECT `+postCols+` FROM posts WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return p, err
}

// ListComments は1つの投稿のコメントを古い順に first 件（素朴な resolver が投稿ごとに呼ぶ = N+1 の「N」）
func (s *Store) ListComments(ctx context.Context, postID uuid.UUID, first int, after *uuid.UUID) ([]*model.Comment, bool, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+commentCols+` FROM comments WHERE post_id = $1 AND ($3::uuid IS NULL OR id > $3) ORDER BY id LIMIT $2`, postID, first+1, after)
	if err != nil {
		return nil, false, err
	}
	cs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*model.Comment, error) { return scanComment(r) })
	if err != nil {
		return nil, false, err
	}
	if len(cs) > first {
		return cs[:first], true, nil
	}
	return cs, false, nil
}

func (s *Store) CreatePost(ctx context.Context, in model.CreatePostInput) (*model.Post, error) {
	return scanPost(s.Pool.QueryRow(ctx, `INSERT INTO posts (title, body, author_name) VALUES ($1, $2, $3) RETURNING `+postCols, in.Title, in.Body, in.AuthorName))
}

// UpdatePost は送られた欄だけ変える（nil は元のまま。day14 と同じ COALESCE）
func (s *Store) UpdatePost(ctx context.Context, id uuid.UUID, in model.UpdatePostInput) (*model.Post, error) {
	p, err := scanPost(s.Pool.QueryRow(ctx, `UPDATE posts SET title = COALESCE($2, title), body = COALESCE($3, body), updated_at = now() WHERE id = $1 RETURNING `+postCols, id, in.Title, in.Body))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return p, err
}

func (s *Store) DeletePost(ctx context.Context, id uuid.UUID) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM posts WHERE id = $1`, id)
	return tag.RowsAffected() == 1, err
}

// CreateComment は親がなければ nil（外部キー違反 23503 を見る。day14 と同じ）
func (s *Store) CreateComment(ctx context.Context, postID uuid.UUID, in model.CreateCommentInput) (*model.Comment, error) {
	c, err := scanComment(s.Pool.QueryRow(ctx, `INSERT INTO comments (post_id, body, author_name) VALUES ($1, $2, $3) RETURNING `+commentCols, postID, in.Body, in.AuthorName))
	if pgErrCode(err) == "23503" {
		return nil, nil
	}
	return c, err
}

func (s *Store) DeleteComment(ctx context.Context, postID, commentID uuid.UUID) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM comments WHERE id = $1 AND post_id = $2`, commentID, postID)
	return tag.RowsAffected() == 1, err
}
