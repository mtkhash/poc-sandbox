package pg

import (
	"context"
	"errors"

	"sns-api/internal/social/internal/core/user"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// User は、user.Users を満たす
type User struct{ Pool *pgxpool.Pool }

const meColumns = `id, name, display_name, bio, is_private, created_at`

func scanMe(row pgx.Row) (user.Me, error) {
	var u user.Me
	err := row.Scan(&u.ID, &u.Name, &u.DisplayName, &u.Bio, &u.IsPrivate, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.Me{}, user.ErrNotFound
	}
	u.CreatedAt = u.CreatedAt.UTC()
	return u, err
}

func (u *User) Me(ctx context.Context, id uuid.UUID) (user.Me, error) {
	return scanMe(u.Pool.QueryRow(ctx, `SELECT `+meColumns+` FROM users WHERE id = $1`, id))
}

// Profile は、プロフィールと数、見ている人（viewer。nil ならログインしていない）が投稿を読めるか、お互いのフォローの状態
func (u *User) Profile(ctx context.Context, viewer *uuid.UUID, name string) (user.Profile, error) {
	var p user.Profile
	var id uuid.UUID
	var following, followedBy string
	err := u.Pool.QueryRow(ctx, `
		SELECT u.id, u.name, u.display_name, u.bio, u.is_private,
		  (SELECT count(*) FROM follows WHERE followee_id = u.id AND status = 'accepted'),
		  (SELECT count(*) FROM follows WHERE follower_id = u.id AND status = 'accepted'),
		  (SELECT count(*) FROM posts WHERE author_id = u.id),
		  COALESCE(`+canSeeSQL+`, false),
		  COALESCE((SELECT status FROM follows WHERE follower_id = $1 AND followee_id = u.id), 'none'),
		  COALESCE((SELECT status FROM follows WHERE follower_id = u.id AND followee_id = $1), 'none')
		FROM users u WHERE u.name = $2`, viewer, name).Scan(
		&id, &p.Name, &p.DisplayName, &p.Bio, &p.IsPrivate, &p.FollowerCount, &p.FollowingCount, &p.PostCount,
		&p.CanSeePosts, &following, &followedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.Profile{}, user.ErrNotFound
	}
	if err != nil {
		return user.Profile{}, err
	}
	if viewer != nil && *viewer != id {
		p.Viewer = &user.Relation{Following: following, FollowedBy: followedBy}
	}
	return p, nil
}

func (u *User) Parts(ctx context.Context, ids []uuid.UUID) ([]user.Part, error) {
	rows, err := u.Pool.Query(ctx, `SELECT id, name, display_name FROM users WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (user.Part, error) {
		var p user.Part
		return p, r.Scan(&p.ID, &p.Name, &p.DisplayName)
	})
}

func (u *User) Atomically(ctx context.Context, f func(user.Tx) error) error {
	tx, err := u.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := f(&userTx{ctx: ctx, tx: tx}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type userTx struct {
	ctx context.Context
	tx  pgx.Tx
}

func (t *userTx) Update(id uuid.UUID, in user.Update) (user.Me, error) {
	return scanMe(t.tx.QueryRow(t.ctx,
		`UPDATE users SET display_name = COALESCE($2, display_name), bio = COALESCE($3, bio), is_private = COALESCE($4, is_private)
		 WHERE id = $1 RETURNING `+meColumns, id, in.DisplayName, in.Bio, in.IsPrivate))
}

func (t *userTx) AcceptPendingFollowers(id uuid.UUID) error {
	_, err := t.tx.Exec(t.ctx, `UPDATE follows SET status = 'accepted' WHERE followee_id = $1 AND status = 'pending'`, id)
	return err
}
