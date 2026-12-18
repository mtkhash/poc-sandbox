package pg

import (
	"context"
	"errors"
	"time"

	"sns-api/internal/account/internal/core/passkey"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Passkey は、passkey.Store を満たす
type Passkey struct{ Pool *pgxpool.Pool }

func (p *Passkey) SaveChallenge(ctx context.Context, id uuid.UUID, kind string, userID *uuid.UUID, session []byte, expires, now time.Time) error {
	_, err := p.Pool.Exec(ctx, `WITH gc AS (DELETE FROM webauthn_challenges WHERE expires_at < $6)
		INSERT INTO webauthn_challenges (id, kind, user_id, session, expires_at) VALUES ($1, $2, $3, $4, $5)`, id, kind, userID, session, expires, now)
	return err
}

// TakeChallenge は、取ると同時に消す（1 つの DELETE … RETURNING。同じチャレンジを 2 回使えない）。期限切れは取れない
func (p *Passkey) TakeChallenge(ctx context.Context, id uuid.UUID, kind string, now time.Time) (*uuid.UUID, []byte, bool, error) {
	var user *uuid.UUID
	var session []byte
	err := p.Pool.QueryRow(ctx, `DELETE FROM webauthn_challenges WHERE id = $1 AND kind = $2 AND expires_at > $3 RETURNING user_id, session`, id, kind, now).Scan(&user, &session)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, false, nil
	}
	return user, session, err == nil, err
}

func (p *Passkey) Add(ctx context.Context, k passkey.Passkey, userID uuid.UUID, now time.Time) error {
	_, err := p.Pool.Exec(ctx, `INSERT INTO passkeys (id, user_id, name, credential, created_at) VALUES ($1, $2, $3, $4, $5)`, k.ID, userID, k.Name, k.Blob, now)
	return err
}

func (p *Passkey) List(ctx context.Context, userID uuid.UUID) ([]passkey.Passkey, error) {
	rows, err := p.Pool.Query(ctx, `SELECT id, name, credential, created_at, last_used_at FROM passkeys WHERE user_id = $1 ORDER BY created_at, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []passkey.Passkey
	for rows.Next() {
		var k passkey.Passkey
		if err := rows.Scan(&k.ID, &k.Name, &k.Blob, &k.CreatedAt, &k.LastUsedAt); err != nil {
			return nil, err
		}
		k.CreatedAt = k.CreatedAt.UTC()
		out = append(out, k)
	}
	return out, rows.Err()
}

func (p *Passkey) ByCredential(ctx context.Context, credID []byte) (passkey.User, passkey.Passkey, bool, error) {
	var u passkey.User
	var k passkey.Passkey
	err := p.Pool.QueryRow(ctx, `SELECT u.id, u.name, k.id, k.name, k.credential FROM passkeys k JOIN users u ON u.id = k.user_id WHERE k.id = $1 AND u.deleted_at IS NULL`, credID).
		Scan(&u.ID, &u.Name, &k.ID, &k.Name, &k.Blob)
	if errors.Is(err, pgx.ErrNoRows) {
		return passkey.User{}, passkey.Passkey{}, false, nil
	}
	return u, k, err == nil, err
}

func (p *Passkey) Update(ctx context.Context, credID, blob []byte, now time.Time) error {
	_, err := p.Pool.Exec(ctx, `UPDATE passkeys SET credential = $2, last_used_at = $3 WHERE id = $1`, credID, blob, now)
	return err
}

func (p *Passkey) Delete(ctx context.Context, userID uuid.UUID, credID []byte) (bool, error) {
	tag, err := p.Pool.Exec(ctx, `DELETE FROM passkeys WHERE id = $1 AND user_id = $2`, credID, userID)
	return tag.RowsAffected() == 1, err
}
