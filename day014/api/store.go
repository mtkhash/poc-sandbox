package main

import (
	"context"
	"errors"

	"board-api/oapi"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// errNotFound は、投稿・コメントがない時。ハンドラーが404にする
var errNotFound = errors.New("not found")

// store はPostgreSQLに保存する。テーブルは db/migrations/ のSQLで作る。
// 小さなAPIなので、生成した型（oapi.Post など）をそのまま返し、DB用の型を別に作らない
// （列を足す時は、仕様・生成した型・SQLの3か所がそろっている必要がある）。
type store struct {
	pool *pgxpool.Pool
}

// commentCount はコメントの数。SELECT・INSERT・UPDATE の RETURNING のどれでも、posts の行ごとに数える
// （仕様に足しただけでは、生成した型に CommentCount が増えるだけで、埋めなければ0のまま。コンパイルも通る）
const postColumns = `id, title, body, author_name,
	(SELECT count(*) FROM comments WHERE comments.post_id = posts.id) AS comment_count,
	created_at, updated_at`

func scanPost(row pgx.Row) (oapi.Post, error) {
	var p oapi.Post
	err := row.Scan(&p.Id, &p.Title, &p.Body, &p.AuthorName, &p.CommentCount, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return oapi.Post{}, errNotFound
	}
	// 日時はUTCで返す（RFC 3339の Z。DBの接続のタイムゾーンに左右されない）
	p.CreatedAt, p.UpdatedAt = p.CreatedAt.UTC(), p.UpdatedAt.UTC()
	return p, err
}

// listPosts は新しい順に limit 件まで。after（前のページの最後のID）があれば、それより古いものだけ。
// IDはUUIDv7（時刻順）なので、id の大小がそのまま作った順になる。
func (s *store) listPosts(ctx context.Context, limit int, after *uuid.UUID) ([]oapi.Post, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+postColumns+` FROM posts WHERE $1::uuid IS NULL OR id < $1 ORDER BY id DESC LIMIT $2`,
		after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	posts := []oapi.Post{} // 0件の時も null ではなく [] にする
	for rows.Next() {
		p, err := scanPost(rows)
		if err != nil {
			return nil, err
		}
		posts = append(posts, p)
	}
	return posts, rows.Err()
}

func (s *store) createPost(ctx context.Context, in oapi.PostCreate) (oapi.Post, error) {
	return scanPost(s.pool.QueryRow(ctx,
		`INSERT INTO posts (title, body, author_name) VALUES ($1, $2, $3) RETURNING `+postColumns,
		in.Title, in.Body, in.AuthorName))
}

func (s *store) getPost(ctx context.Context, id uuid.UUID) (oapi.Post, error) {
	return scanPost(s.pool.QueryRow(ctx, `SELECT `+postColumns+` FROM posts WHERE id = $1`, id))
}

// updatePost は送られたフィールドだけを変える。送られなかった（nil）フィールドは NULL として渡り、
// COALESCE で元の値のまま。仕様で null は受け付けないので、「null にしたい」と区別する必要はない。
func (s *store) updatePost(ctx context.Context, id uuid.UUID, in oapi.PostUpdate) (oapi.Post, error) {
	return scanPost(s.pool.QueryRow(ctx,
		`UPDATE posts SET
		   title       = COALESCE($2, title),
		   body        = COALESCE($3, body),
		   author_name = COALESCE($4, author_name),
		   updated_at  = now()
		 WHERE id = $1 RETURNING `+postColumns,
		id, in.Title, in.Body, in.AuthorName))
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

const commentColumns = `id, post_id, body, author_name, created_at`

func scanComment(row pgx.Row) (oapi.Comment, error) {
	var c oapi.Comment
	err := row.Scan(&c.Id, &c.PostId, &c.Body, &c.AuthorName, &c.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return oapi.Comment{}, errNotFound
	}
	c.CreatedAt = c.CreatedAt.UTC()
	return c, err
}

// listComments は古い順に limit 件まで。投稿がなければ errNotFound（コメントが0件の時と区別する）。
func (s *store) listComments(ctx context.Context, postID uuid.UUID, limit int, after *uuid.UUID) ([]oapi.Comment, error) {
	var exists bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM posts WHERE id = $1)`, postID).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, errNotFound
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+commentColumns+` FROM comments
		 WHERE post_id = $1 AND ($2::uuid IS NULL OR id > $2) ORDER BY id LIMIT $3`,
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

func (s *store) createComment(ctx context.Context, postID uuid.UUID, in oapi.CommentCreate) (oapi.Comment, error) {
	c, err := scanComment(s.pool.QueryRow(ctx,
		`INSERT INTO comments (post_id, body, author_name) VALUES ($1, $2, $3) RETURNING `+commentColumns,
		postID, in.Body, in.AuthorName))
	// 23503 = foreign_key_violation（親の投稿がない）。先に確かめるより、入れてみて外部キーに任せる
	// （確かめてから入れるまでの間に投稿が消されても、正しく404になる）
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return oapi.Comment{}, errNotFound
	}
	return c, err
}

func (s *store) deleteComment(ctx context.Context, postID, commentID uuid.UUID) error {
	// post_id も条件に入れる（別の投稿のコメントIDを、この投稿のURLで消せないように）
	tag, err := s.pool.Exec(ctx, `DELETE FROM comments WHERE id = $1 AND post_id = $2`, commentID, postID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNotFound
	}
	return nil
}
