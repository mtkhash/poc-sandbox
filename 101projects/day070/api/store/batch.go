package store

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/mtkhash/poc-sandbox/day070/api/graph/model"
)

// DataLoader から呼ぶ、まとめて取る問い合わせ（day70 ステップ3）

// PostsByIDs は ids の投稿を1本で取る（Comment.post 用）
func (s *Store) PostsByIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]*model.Post, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+postCols+` FROM posts WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	ps, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*model.Post, error) { return scanPost(r) })
	if err != nil {
		return nil, err
	}
	m := make(map[uuid.UUID]*model.Post, len(ps))
	for _, p := range ps {
		m[p.ID] = p
	}
	return m, nil
}

// CommentsByPostIDs は投稿ごとに古い順の先頭 perPost 件を1本で取る（Post.comments 用）。
// まとめた SQL に LIMIT を付けると全体で perPost 件になるので、投稿ごとに番号を振って絞る
func (s *Store) CommentsByPostIDs(ctx context.Context, postIDs []uuid.UUID, perPost int) (map[uuid.UUID][]*model.Comment, error) {
	rows, err := s.Pool.Query(ctx, `
SELECT `+commentCols+` FROM (
  SELECT `+commentCols+`, ROW_NUMBER() OVER (PARTITION BY post_id ORDER BY id) AS rn
  FROM comments WHERE post_id = ANY($1)
) c WHERE rn <= $2 ORDER BY post_id, id`, postIDs, perPost)
	if err != nil {
		return nil, err
	}
	cs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*model.Comment, error) { return scanComment(r) })
	if err != nil {
		return nil, err
	}
	m := make(map[uuid.UUID][]*model.Comment, len(postIDs))
	for _, c := range cs {
		m[c.PostID] = append(m[c.PostID], c)
	}
	return m, nil
}
