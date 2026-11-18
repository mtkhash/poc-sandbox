package pg

import (
	"context"
	"errors"

	"sns-api/internal/account/internal/core/account"
	"sns-api/internal/account/internal/core/identity"
	"sns-api/internal/shared/datakey"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Identity は、identity.Users を満たす
type Identity struct {
	Pool *pgxpool.Pool
	Keys *datakey.Keyring // day60 ステップ3
}

func (i *Identity) ByIdentity(ctx context.Context, provider, subject string) (identity.User, error) {
	var u identity.User
	err := i.Pool.QueryRow(ctx,
		`SELECT id, name FROM users WHERE deleted_at IS NULL AND id = (SELECT user_id FROM identities WHERE provider = $1 AND subject = $2)`,
		provider, subject).Scan(&u.ID, &u.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.User{}, identity.ErrNotFound
	}
	return u, err
}

func (i *Identity) Link(ctx context.Context, userID uuid.UUID, provider, subject, email string, emailVerified bool) (uuid.UUID, error) {
	var owner uuid.UUID
	err := i.Pool.QueryRow(ctx,
		`INSERT INTO identities (provider, subject, user_id, email, email_verified) VALUES ($1, $2, $3, NULLIF($4, ''), $5)
		 ON CONFLICT (provider, subject) DO UPDATE SET provider = EXCLUDED.provider
		 RETURNING user_id`, provider, subject, userID, email, emailVerified).Scan(&owner)
	if isUnique(err, "identities_user_id_provider_key") {
		return uuid.Nil, identity.ErrHasIdentity
	}
	return owner, err
}

func (i *Identity) List(ctx context.Context, userID uuid.UUID) (identity.Identities, error) {
	out := identity.Identities{Items: []identity.Identity{}}
	if err := i.Pool.QueryRow(ctx, `SELECT password_hash IS NOT NULL FROM users WHERE id = $1`, userID).Scan(&out.HasPassword); err != nil {
		return out, err
	}
	rows, err := i.Pool.Query(ctx, `SELECT provider, email, created_at FROM identities WHERE user_id = $1 ORDER BY created_at`, userID)
	if err != nil {
		return out, err
	}
	out.Items, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (identity.Identity, error) {
		var x identity.Identity
		err := r.Scan(&x.Provider, &x.Email, &x.CreatedAt)
		x.CreatedAt = x.CreatedAt.UTC()
		return x, err
	})
	return out, err
}

func (i *Identity) Atomically(ctx context.Context, f func(identity.Tx) error) error {
	tx, err := i.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := f(&identityTx{ctx: ctx, tx: tx, keys: i.Keys}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type identityTx struct {
	ctx  context.Context
	tx   pgx.Tx
	keys *datakey.Keyring
}

func (t *identityTx) CreateUser(name, displayName string) (identity.User, error) {
	if t.keys != nil {
		me, err := createSealed(t.ctx, t.keys, t.tx, name, displayName, nil)
		if errors.Is(err, account.ErrNameTaken) {
			return identity.User{}, identity.ErrNameTaken
		}
		return identity.User{ID: me.ID, Name: me.Name}, err
	}
	var u identity.User
	err := t.tx.QueryRow(t.ctx, `INSERT INTO users (name, display_name) VALUES ($1, $2) RETURNING id, name`, name, displayName).Scan(&u.ID, &u.Name)
	if isUnique(err, "users_name_key") {
		return identity.User{}, identity.ErrNameTaken
	}
	return u, err
}

func (t *identityTx) AddIdentity(userID uuid.UUID, provider, subject, email string, emailVerified bool) error {
	_, err := t.tx.Exec(t.ctx,
		`INSERT INTO identities (provider, subject, user_id, email, email_verified) VALUES ($1, $2, $3, NULLIF($4, ''), $5)`,
		provider, subject, userID, email, emailVerified)
	if isUnique(err, "identities_pkey") {
		return identity.ErrIdentityTaken
	}
	return err
}

func (t *identityTx) LockUser(userID uuid.UUID) error {
	_, err := t.tx.Exec(t.ctx, `SELECT 1 FROM users WHERE id = $1 FOR UPDATE`, userID)
	return err
}

func (t *identityTx) HasPassword(userID uuid.UUID) (bool, error) {
	var has bool
	err := t.tx.QueryRow(t.ctx, `SELECT password_hash IS NOT NULL FROM users WHERE id = $1`, userID).Scan(&has)
	return has, err
}

func (t *identityTx) CountIdentities(userID uuid.UUID, exceptProvider string) (int, error) {
	var n int
	err := t.tx.QueryRow(t.ctx, `SELECT count(*) FROM identities WHERE user_id = $1 AND provider <> $2`, userID, exceptProvider).Scan(&n)
	return n, err
}

func (t *identityTx) Linked(userID uuid.UUID, provider string) (bool, error) {
	var linked bool
	err := t.tx.QueryRow(t.ctx, `SELECT EXISTS (SELECT 1 FROM identities WHERE user_id = $1 AND provider = $2)`, userID, provider).Scan(&linked)
	return linked, err
}

func (t *identityTx) DeleteIdentity(userID uuid.UUID, provider string) error {
	_, err := t.tx.Exec(t.ctx, `DELETE FROM identities WHERE user_id = $1 AND provider = $2`, userID, provider)
	return err
}
