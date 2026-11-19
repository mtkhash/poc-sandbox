package pg

import (
	"context"
	"errors"

	"sns-api/internal/shared/datakey"
	"sns-api/internal/social/internal/core/follow"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Follow は、follow.Follows を満たす
type Follow struct {
	Pool *pgxpool.Pool
	Keys *datakey.Keyring // day60 ステップ3
}

// UserRef は、名前から id と鍵の有無を引く（フォローの前に）
func (f *Follow) UserRef(ctx context.Context, name string) (uuid.UUID, bool, error) {
	var id uuid.UUID
	var private bool
	err := f.Pool.QueryRow(ctx, `SELECT id, is_private FROM users WHERE name = $1`, name).Scan(&id, &private)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, follow.ErrNotFound
	}
	return id, private, err
}

// Follow は、status で入れる。もうあれば今の状態を返す
func (f *Follow) Follow(ctx context.Context, follower, followee uuid.UUID, status follow.Status) (follow.Status, error) {
	var got string
	err := f.Pool.QueryRow(ctx, `
		WITH ins AS (
		  INSERT INTO follows (follower_id, followee_id, status) VALUES ($1, $2, $3)
		  ON CONFLICT DO NOTHING RETURNING status)
		SELECT status FROM ins UNION ALL SELECT status FROM follows WHERE follower_id = $1 AND followee_id = $2
		LIMIT 1`, follower, followee, string(status)).Scan(&got)
	return follow.Status(got), err
}

func (f *Follow) Unfollow(ctx context.Context, follower, followee uuid.UUID) error {
	_, err := f.Pool.Exec(ctx, `DELETE FROM follows WHERE follower_id = $1 AND followee_id = $2`, follower, followee)
	return err
}

func (f *Follow) Requests(ctx context.Context, me uuid.UUID) ([]follow.Summary, error) {
	rows, err := f.Pool.Query(ctx, `
		SELECT u.id, u.name, u.display_name, u.display_name_enc FROM follows f JOIN users u ON u.id = f.follower_id
		WHERE f.followee_id = $1 AND f.status = 'pending' ORDER BY f.created_at`, me)
	if err != nil {
		return nil, err
	}
	type sealed struct {
		id  uuid.UUID
		s   follow.Summary
		dn  *string
		enc []byte
	}
	ss, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (sealed, error) {
		var s sealed
		return s, r.Scan(&s.id, &s.s.Name, &s.dn, &s.enc)
	})
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(ss))
	for i, s := range ss {
		ids[i] = s.id
	}
	set, err := f.Keys.Get(ctx, ids...) // day60 ステップ3
	if err != nil {
		return nil, err
	}
	out := make([]follow.Summary, len(ss))
	for i, s := range ss {
		out[i] = s.s
		out[i].DisplayName = set.Text(s.id, fieldDisplayName, s.dn, s.enc, goneName)
	}
	return out, nil
}

func (f *Follow) Approve(ctx context.Context, me uuid.UUID, from string) error {
	return f.answer(ctx, `UPDATE follows f SET status = 'accepted' FROM users u WHERE u.name = $2 AND f.follower_id = u.id AND f.followee_id = $1 AND f.status = 'pending'`, me, from)
}

func (f *Follow) Reject(ctx context.Context, me uuid.UUID, from string) error {
	return f.answer(ctx, `DELETE FROM follows f USING users u WHERE u.name = $2 AND f.follower_id = u.id AND f.followee_id = $1 AND f.status = 'pending'`, me, from)
}

// answer は、承認待ちを書き換える。承認待ちがなければ ErrNotFound
func (f *Follow) answer(ctx context.Context, q string, me uuid.UUID, from string) error {
	tag, err := f.Pool.Exec(ctx, q, me, from)
	if err == nil && tag.RowsAffected() == 0 {
		return follow.ErrNotFound
	}
	return err
}
