package pg

import (
	"context"

	"sns-api/internal/social/internal/core/media"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Erase は、erase.Store を満たす（day60 ステップ2）
type Erase struct{ Pool *pgxpool.Pool }

func (e *Erase) Counterparts(ctx context.Context, id uuid.UUID) ([]string, error) {
	rows, err := e.Pool.Query(ctx, `
		SELECT name FROM users WHERE id <> $1 AND id IN (
		  SELECT followee_id FROM follows WHERE follower_id = $1
		  UNION SELECT follower_id FROM follows WHERE followee_id = $1
		  UNION SELECT p.author_id FROM likes l JOIN posts p ON p.id = l.post_id WHERE l.user_id = $1)`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (e *Erase) DeletePosts(ctx context.Context, id uuid.UUID) error {
	return pgx.BeginFunc(ctx, e.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM post_media WHERE post_id IN (SELECT id FROM posts WHERE author_id = $1)`, id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM posts WHERE author_id = $1`, id)
		return err
	})
}

func (e *Erase) DeleteRelations(ctx context.Context, id uuid.UUID) error {
	return pgx.BeginFunc(ctx, e.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM likes WHERE user_id = $1`, id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM follows WHERE follower_id = $1 OR followee_id = $1`, id)
		return err
	})
}

func (e *Erase) Uploads(ctx context.Context, id uuid.UUID) ([]media.Record, error) {
	rows, err := e.Pool.Query(ctx, `UPDATE uploads SET state = 'deleting' WHERE owner_id = $1 RETURNING id, owner_id, COALESCE(content_type, '')`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (media.Record, error) {
		var m media.Record
		err := r.Scan(&m.ID, &m.Owner, &m.ContentType)
		return m, err
	})
}

func (e *Erase) DeleteNoticesBy(ctx context.Context, name string) error {
	_, err := e.Pool.Exec(ctx, `DELETE FROM notifications WHERE data->>'by' = $1`, name)
	return err
}
