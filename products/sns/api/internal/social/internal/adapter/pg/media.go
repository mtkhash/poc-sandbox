package pg

import (
	"context"
	"errors"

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
