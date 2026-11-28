package pg

import (
	"context"
	"errors"

	"sns-api/internal/shared/datakey"
	"sns-api/internal/social/internal/core/review"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Review は、review.Store を満たす（day67 ステップ5）。待ち行列は見える範囲の決まり（canSeeSQL）を通らない。確かめる人だけが呼べる
type Review struct {
	Pool *pgxpool.Pool
	Keys *datakey.Keyring
}

func (r *Review) IsModerator(ctx context.Context, id uuid.UUID) (bool, error) {
	var ok bool
	err := r.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM moderators WHERE user_id = $1)`, id).Scan(&ok)
	return ok, err
}

func (r *Review) Queue(ctx context.Context, n, max int) ([]review.Item, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT p.id, p.author_id, u.name, p.body, p.body_enc, p.created_at, m.verdict, m.categories, m.reason, m.attempts, p.hidden_at IS NOT NULL
		FROM moderations m JOIN posts p ON p.id = m.post_id JOIN users u ON u.id = p.author_id
		WHERE (m.verdict IN ('review', 'block') OR (m.verdict = 'unchecked' AND m.attempts >= $2))
		  AND NOT EXISTS (SELECT 1 FROM moderation_decisions d WHERE d.post_id = m.post_id)
		ORDER BY m.created_at LIMIT $1`, n, max)
	if err != nil {
		return nil, err
	}
	type sealed struct {
		review.Item
		author uuid.UUID
		body   *string
		enc    []byte
	}
	ss, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (sealed, error) {
		var s sealed
		err := row.Scan(&s.PostID, &s.author, &s.Author, &s.body, &s.enc, &s.CreatedAt, &s.Verdict, &s.Categories, &s.Reason, &s.Attempts, &s.Hidden)
		s.CreatedAt = s.CreatedAt.UTC()
		return s, err
	})
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(ss))
	for i, s := range ss {
		ids[i] = s.author
	}
	set, err := r.Keys.Get(ctx, ids...)
	if err != nil {
		return nil, err
	}
	out := make([]review.Item, len(ss))
	for i, s := range ss {
		out[i] = s.Item
		out[i].Body = set.Text(s.author, fieldBody, s.body, s.enc, goneBody)
	}
	return out, nil
}

// Decide は、投稿の行を FOR UPDATE で掴んでから書く。2人が同時に決めても順に並び、後にコミットした方の隠す・戻すが残る（記録は両方）
func (r *Review) Decide(ctx context.Context, moderator, post uuid.UUID, hide bool, note string) (string, error) {
	var author string
	err := pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT u.name FROM posts p JOIN users u ON u.id = p.author_id WHERE p.id = $1 FOR UPDATE OF p`, post).Scan(&author)
		if errors.Is(err, pgx.ErrNoRows) {
			return review.ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE posts SET hidden_at = CASE WHEN $2 THEN COALESCE(hidden_at, now()) END WHERE id = $1`, post, hide); err != nil {
			return err
		}
		action := "keep"
		if hide {
			action = "hide"
		}
		_, err = tx.Exec(ctx, `INSERT INTO moderation_decisions (post_id, moderator_id, action, note) VALUES ($1, $2, $3, $4)`, post, moderator, action, note)
		return err
	})
	return author, err
}
