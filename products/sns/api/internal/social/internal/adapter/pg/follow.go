package pg

import (
	"context"
	"errors"

	"sns-api/internal/shared/datakey"
	"sns-api/internal/social/internal/core/follow"
	"sns-api/internal/social/internal/core/relation"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Follow は、follow.Follows を満たす
type Follow struct {
	Pool *pgxpool.Pool
	Keys *datakey.Keyring // day60 ステップ3
}

// UserID は、名前から id を引く
func (f *Follow) UserID(ctx context.Context, name string) (uuid.UUID, error) {
	var id uuid.UUID
	err := f.Pool.QueryRow(ctx, `SELECT id FROM users WHERE name = $1`, name).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, follow.ErrNotFound
	}
	return id, err
}

// Follow は、相手の行を FOR SHARE で押さえてから decide に聞いて入れる（day89 ステップ3）。押さえずに読むと、読んでから入れるまでの間に
// 相手が鍵を外し、公開アカウントに承認待ちが残った（始まりが 0.5 ミリ秒ずれると 200 回中 200 回）。
// FOR SHARE 同士は待たないので、同じ人へのフォローは並べて進む。待つのは、相手がプロフィールを書き換えている間だけ
func (f *Follow) Follow(ctx context.Context, follower uuid.UUID, target string, decide func(relation.Account) (relation.Status, error)) (relation.Status, error) {
	var got relation.Status
	err := pgx.BeginFunc(ctx, f.Pool, func(tx pgx.Tx) error {
		var a relation.Account
		err := tx.QueryRow(ctx, `SELECT id, is_private FROM users WHERE name = $1 FOR SHARE`, target).Scan(&a.ID, &a.Private)
		if errors.Is(err, pgx.ErrNoRows) {
			return follow.ErrNotFound
		}
		if err != nil {
			return err
		}
		status, err := decide(a)
		if err != nil {
			return err
		}
		// もうあれば今の状態を返す
		return tx.QueryRow(ctx, `
			WITH ins AS (
			  INSERT INTO follows (follower_id, followee_id, status) VALUES ($1, $2, $3)
			  ON CONFLICT DO NOTHING RETURNING status)
			SELECT status FROM ins UNION ALL SELECT status FROM follows WHERE follower_id = $1 AND followee_id = $2
			LIMIT 1`, follower, a.ID, string(status)).Scan(&got)
	})
	return got, err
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
