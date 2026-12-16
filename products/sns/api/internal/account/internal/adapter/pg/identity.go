package pg

import (
	"context"
	"crypto/sha256"
	"errors"
	"time"

	"sns-api/internal/account/internal/core/account"
	"sns-api/internal/account/internal/core/identity"
	"sns-api/internal/shared/datakey"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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

// ---- 1回だけ通す値・ログインを終わらせる（day60 ステップ5） ----

// execer は、プールとトランザクションの両方
type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// useOnce は、値の SHA-256 を used_once に入れる。入った（初めて）なら true。同時に2つ来ても、主キーで片方だけが入る
func useOnce(ctx context.Context, q execer, kind, value string, expires time.Time) (bool, error) {
	h := sha256.Sum256([]byte(value))
	tag, err := q.Exec(ctx, `INSERT INTO used_once (kind, value_hash, expires_at) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, kind, h[:], expires)
	return tag.RowsAffected() == 1, err
}

func (i *Identity) UseOnce(ctx context.Context, kind, value string, expires time.Time) (bool, error) {
	return useOnce(ctx, i.Pool, kind, value, expires)
}

func (t *identityTx) UseOnce(kind, value string, expires time.Time) (bool, error) {
	return useOnce(t.ctx, t.tx, kind, value, expires)
}

// SweepExpired は、期限を過ぎた行を消す（消す係のついでに呼ぶ）。消した行の数を返す。
//   - used_once: 期限の後は、ID トークン・logout token の期限の確かめで断られる
//   - refresh_tokens（day90 ステップ5）: 同じ家系（family）が全部期限切れの時だけ消す。生きている家系の古い行は、使い回しを見つけて家系ごと止めるのに要る。
//     消していなかった時は、2,898 行のうち 2,807 行が期限切れだった
func (i *Identity) SweepExpired(ctx context.Context) (int64, error) {
	used, err := i.Pool.Exec(ctx, `DELETE FROM used_once WHERE expires_at < now()`)
	if err != nil {
		return 0, err
	}
	tokens, err := i.Pool.Exec(ctx, `DELETE FROM refresh_tokens r WHERE expires_at < now()
		AND NOT EXISTS (SELECT 1 FROM refresh_tokens l WHERE l.family = r.family AND l.expires_at >= now())`)
	return used.RowsAffected() + tokens.RowsAffected(), err
}

// EndSessions は、世代を進め（出したアクセストークンが次の要求から断られる）、リフレッシュトークンを全部止める。パスワードのリセットと同じ2つ。
// ロックの順は users → refresh_tokens（リセット・退会の受け付けと同じ）
func (i *Identity) EndSessions(ctx context.Context, userID uuid.UUID) error {
	return pgx.BeginFunc(ctx, i.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE users SET token_generation = token_generation + 1 WHERE id = $1`, userID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, userID)
		return err
	})
}
