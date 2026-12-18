package pg

import (
	"context"
	"errors"

	"sns-api/internal/shared/datakey"
	"sns-api/internal/social/internal/core/user"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// User は、user.Users を満たす
type User struct {
	Pool *pgxpool.Pool
	Keys *datakey.Keyring // 表示名・自己紹介の暗号化の鍵（day60 ステップ3）。nil なら平文
}

const meColumns = `id, name, display_name, display_name_enc, bio, bio_enc, is_private, created_at`

func scanMe(ctx context.Context, keys *datakey.Keyring, row pgx.Row) (user.Me, error) {
	var u user.Me
	var dn *string
	var bio string
	var dnEnc, bioEnc []byte
	err := row.Scan(&u.ID, &u.Name, &dn, &dnEnc, &bio, &bioEnc, &u.IsPrivate, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.Me{}, user.ErrNotFound
	}
	if err != nil {
		return user.Me{}, err
	}
	u.CreatedAt = u.CreatedAt.UTC()
	u.DisplayName, u.Bio, err = openProfile(ctx, keys, u.ID, dn, dnEnc, bio, bioEnc)
	return u, err
}

// openProfile は、表示名と自己紹介の暗号の列を開く（day60 ステップ3）。暗号化の前の行は平文の列のまま
func openProfile(ctx context.Context, keys *datakey.Keyring, id uuid.UUID, dn *string, dnEnc []byte, bio string, bioEnc []byte) (string, string, error) {
	if dnEnc == nil && bioEnc == nil {
		return deref(dn), bio, nil
	}
	set, err := keys.Get(ctx, id)
	if err != nil {
		return "", "", err
	}
	return set.Text(id, fieldDisplayName, dn, dnEnc, goneName), set.Text(id, fieldBio, &bio, bioEnc, ""), nil
}

func deref(s *string) string {
	if s == nil {
		return goneName
	}
	return *s
}

func (u *User) Me(ctx context.Context, id uuid.UUID) (user.Me, error) {
	return scanMe(ctx, u.Keys, u.Pool.QueryRow(ctx, `SELECT `+meColumns+` FROM users WHERE id = $1`, id))
}

// Profile は、プロフィールと数、見ている人（viewer。nil ならログインしていない）が投稿を読めるか、お互いのフォローの状態
func (u *User) Profile(ctx context.Context, viewer *uuid.UUID, name string) (user.Profile, error) {
	var p user.Profile
	var id uuid.UUID
	var following, followedBy string
	var dn *string
	var dnEnc, bioEnc []byte
	err := u.Pool.QueryRow(ctx, `
		SELECT u.id, u.name, u.display_name, u.display_name_enc, u.bio, u.bio_enc, u.is_private,
		  (SELECT count(*) FROM follows WHERE followee_id = u.id AND status = 'accepted'),
		  (SELECT count(*) FROM follows WHERE follower_id = u.id AND status = 'accepted'),
		  (SELECT count(*) FROM posts WHERE author_id = u.id),
		  COALESCE(`+canSeeSQL+`, false),
		  COALESCE((SELECT status FROM follows WHERE follower_id = $1 AND followee_id = u.id), 'none'),
		  COALESCE((SELECT status FROM follows WHERE follower_id = u.id AND followee_id = $1), 'none')
		FROM users u WHERE u.name = $2`, viewer, name).Scan(
		&id, &p.Name, &dn, &dnEnc, &p.Bio, &bioEnc, &p.IsPrivate, &p.FollowerCount, &p.FollowingCount, &p.PostCount,
		&p.CanSeePosts, &following, &followedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.Profile{}, user.ErrNotFound
	}
	if err != nil {
		return user.Profile{}, err
	}
	if p.DisplayName, p.Bio, err = openProfile(ctx, u.Keys, id, dn, dnEnc, p.Bio, bioEnc); err != nil {
		return user.Profile{}, err
	}
	if viewer != nil && *viewer != id {
		p.Viewer = &user.Relation{Following: following, FollowedBy: followedBy}
	}
	return p, nil
}

func (u *User) Parts(ctx context.Context, ids []uuid.UUID) ([]user.Part, error) {
	rows, err := u.Pool.Query(ctx, `SELECT id, name, display_name, display_name_enc FROM users WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	type sealed struct {
		p   user.Part
		dn  *string
		enc []byte
	}
	ss, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (sealed, error) {
		var s sealed
		return s, r.Scan(&s.p.ID, &s.p.Name, &s.dn, &s.enc)
	})
	if err != nil {
		return nil, err
	}
	set, err := u.Keys.Get(ctx, ids...)
	if err != nil {
		return nil, err
	}
	out := make([]user.Part, len(ss))
	for i, s := range ss {
		out[i] = s.p
		out[i].DisplayName = set.Text(s.p.ID, fieldDisplayName, s.dn, s.enc, goneName)
	}
	return out, nil
}

func (u *User) Atomically(ctx context.Context, f func(user.Tx) error) error {
	tx, err := u.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := f(&userTx{ctx: ctx, tx: tx, keys: u.Keys}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type userTx struct {
	ctx  context.Context
	tx   pgx.Tx
	keys *datakey.Keyring
}

func (t *userTx) Update(id uuid.UUID, in user.Update) (user.Me, error) {
	if t.keys == nil {
		// 平文で書く。前に暗号の列に書いた値は消す（平文の列が正）
		return scanMe(t.ctx, nil, t.tx.QueryRow(t.ctx,
			`UPDATE users SET display_name = COALESCE($2, display_name), bio = COALESCE($3, bio), is_private = COALESCE($4, is_private),
			   display_name_enc = CASE WHEN $2::text IS NULL THEN display_name_enc END, bio_enc = CASE WHEN $3::text IS NULL THEN bio_enc END
			 WHERE id = $1 RETURNING `+meColumns, id, in.DisplayName, in.Bio, in.IsPrivate))
	}
	// 暗号の列にだけ書き、平文の列は空にする（day60 ステップ3）。users の CHECK（表示名 1〜50 文字など）は平文の列にしかないので、
	// 暗号化した値は、アプリ（openapi.yaml の検証）だけが守る
	var dnEnc, bioEnc []byte
	var err error
	if in.DisplayName != nil {
		if dnEnc, err = t.keys.Seal(t.ctx, id, fieldDisplayName, *in.DisplayName); err != nil {
			return user.Me{}, err
		}
	}
	if in.Bio != nil {
		if bioEnc, err = t.keys.Seal(t.ctx, id, fieldBio, *in.Bio); err != nil {
			return user.Me{}, err
		}
	}
	return scanMe(t.ctx, t.keys, t.tx.QueryRow(t.ctx,
		`UPDATE users SET display_name = CASE WHEN $2::bytea IS NULL THEN display_name END, display_name_enc = COALESCE($2, display_name_enc),
		   bio = CASE WHEN $3::bytea IS NULL THEN bio ELSE '' END, bio_enc = COALESCE($3, bio_enc), is_private = COALESCE($4, is_private)
		 WHERE id = $1 RETURNING `+meColumns, id, dnEnc, bioEnc, in.IsPrivate))
}

func (t *userTx) AcceptPendingFollowers(id uuid.UUID) error {
	_, err := t.tx.Exec(t.ctx, `UPDATE follows SET status = 'accepted' WHERE followee_id = $1 AND status = 'pending'`, id)
	return err
}
