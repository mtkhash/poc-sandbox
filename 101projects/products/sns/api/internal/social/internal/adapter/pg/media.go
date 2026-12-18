package pg

import (
	"context"
	"errors"
	"time"

	"sns-api/internal/social/internal/core/media"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Uploads は、media.Uploads を満たす（day55）
type Uploads struct{ Pool *pgxpool.Pool }

func (u *Uploads) Create(ctx context.Context, r media.Record) error {
	_, err := u.Pool.Exec(ctx, `INSERT INTO uploads (id, owner_id, size, expires_at) VALUES ($1, $2, $3, $4)`, r.ID, r.Owner, r.Size, r.ExpiresAt)
	return err
}

func (u *Uploads) Get(ctx context.Context, id uuid.UUID) (media.Record, error) {
	r := media.Record{ID: id}
	var ct *string
	var w, h *int
	err := u.Pool.QueryRow(ctx, `SELECT owner_id, size, state, content_type, width, height, expires_at FROM uploads WHERE id = $1`, id).
		Scan(&r.Owner, &r.Size, &r.State, &ct, &w, &h, &r.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, media.ErrNotFound
	}
	if ct != nil {
		r.ContentType, r.Width, r.Height = *ct, *w, *h
	}
	return r, err
}

func (u *Uploads) MarkReady(ctx context.Context, id uuid.UUID, m media.Media) error {
	_, err := u.Pool.Exec(ctx, `UPDATE uploads SET state = 'ready', content_type = $2, size = $3, width = $4, height = $5 WHERE id = $1`,
		id, m.ContentType, m.Size, m.Width, m.Height)
	return err
}

func (u *Uploads) MarkRejected(ctx context.Context, id uuid.UUID) error {
	_, err := u.Pool.Exec(ctx, `UPDATE uploads SET state = 'rejected' WHERE id = $1`, id)
	return err
}

// Claim は、消す物を deleting にする（day55 ステップ5）。ready → attached（投稿に付ける）と同じ行を書き換えるので、
// 付けている途中の行は SKIP LOCKED で飛ばし、付け終わった行は state が ready でなくなるので当たらない
func (u *Uploads) Claim(ctx context.Context, before time.Time, limit int) ([]media.Record, error) {
	rows, err := u.Pool.Query(ctx, `
		UPDATE uploads SET state = 'deleting' WHERE id IN (
		  SELECT id FROM uploads
		  WHERE (state IN ('pending', 'ready', 'rejected') AND created_at < $1) OR state = 'deleting'
		  ORDER BY created_at LIMIT $2 FOR UPDATE SKIP LOCKED)
		RETURNING id, owner_id, COALESCE(content_type, '')`, before, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (media.Record, error) {
		var m media.Record
		err := r.Scan(&m.ID, &m.Owner, &m.ContentType)
		return m, err
	})
}

func (u *Uploads) Delete(ctx context.Context, id uuid.UUID) error {
	_, err := u.Pool.Exec(ctx, `DELETE FROM uploads WHERE id = $1 AND state = 'deleting'`, id)
	return err
}
