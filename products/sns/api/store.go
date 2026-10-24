package main

import (
	"context"
	"errors"
	"time"

	"sns-api/oapi"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	errNotFound       = errors.New("not found")
	errNameTaken      = errors.New("name taken")
	errRefreshInvalid = errors.New("refresh token invalid")
)

// store は PostgreSQL に保存する。テーブルは db/migrations/ の SQL で作る。
type store struct {
	pool *pgxpool.Pool
}

// ---- 利用者 ----

const meColumns = `id, name, display_name, bio, is_private, created_at`

func scanMe(row pgx.Row, extra ...any) (oapi.Me, error) {
	var u oapi.Me
	err := row.Scan(append([]any{&u.Id, &u.Name, &u.DisplayName, &u.Bio, &u.IsPrivate, &u.CreatedAt}, extra...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return oapi.Me{}, errNotFound
	}
	u.CreatedAt = u.CreatedAt.UTC()
	return u, err
}

func (s *store) createUser(ctx context.Context, in oapi.UserCreate, passwordHash string) (oapi.Me, error) {
	u, err := scanMe(s.pool.QueryRow(ctx,
		`INSERT INTO users (name, display_name, password_hash) VALUES ($1, $2, $3) RETURNING `+meColumns,
		in.Name, in.DisplayName, passwordHash))
	if isUnique(err, "users_name_key") {
		return oapi.Me{}, errNameTaken
	}
	return u, err
}

func (s *store) userByName(ctx context.Context, name string) (oapi.Me, string, error) {
	var hash string
	u, err := scanMe(s.pool.QueryRow(ctx, `SELECT `+meColumns+`, COALESCE(password_hash, '') FROM users WHERE name = $1`, name), &hash)
	return u, hash, err
}

// ---- リフレッシュトークン（day23 と同じ） ----

func (s *store) createRefresh(ctx context.Context, tokenHash []byte, userID, family uuid.UUID, expires time.Time) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO refresh_tokens (token_hash, user_id, family, expires_at) VALUES ($1, $2, $3, $4)`,
		tokenHash, userID, family, expires)
	return err
}

// rotateRefresh は、古いトークンを使用済みにして新しいものを入れる。使用済みのものがもう一度来たら、盗まれたとみなして鎖ごと止める
func (s *store) rotateRefresh(ctx context.Context, oldHash, newHash []byte, expires time.Time) (oapi.Me, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return oapi.Me{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var userID, family uuid.UUID
	var used, revoked, expired bool
	err = tx.QueryRow(ctx,
		`SELECT user_id, family, used_at IS NOT NULL, revoked_at IS NOT NULL, expires_at <= now()
		 FROM refresh_tokens WHERE token_hash = $1 FOR UPDATE`, oldHash).Scan(&userID, &family, &used, &revoked, &expired)
	if errors.Is(err, pgx.ErrNoRows) {
		return oapi.Me{}, errRefreshInvalid
	}
	if err != nil {
		return oapi.Me{}, err
	}
	if used && !revoked {
		if _, err := tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = now() WHERE family = $1 AND revoked_at IS NULL`, family); err != nil {
			return oapi.Me{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return oapi.Me{}, err
		}
		return oapi.Me{}, errRefreshInvalid
	}
	if used || revoked || expired {
		return oapi.Me{}, errRefreshInvalid
	}
	if _, err := tx.Exec(ctx, `UPDATE refresh_tokens SET used_at = now() WHERE token_hash = $1`, oldHash); err != nil {
		return oapi.Me{}, err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO refresh_tokens (token_hash, user_id, family, expires_at) VALUES ($1, $2, $3, $4)`,
		newHash, userID, family, expires); err != nil {
		return oapi.Me{}, err
	}
	u, err := scanMe(tx.QueryRow(ctx, `SELECT `+meColumns+` FROM users WHERE id = $1`, userID))
	if err != nil {
		return oapi.Me{}, err
	}
	return u, tx.Commit(ctx)
}

func (s *store) revokeRefresh(ctx context.Context, tokenHash []byte) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = now()
		 WHERE family = (SELECT family FROM refresh_tokens WHERE token_hash = $1) AND revoked_at IS NULL`, tokenHash)
	return err
}

// ---- 外の IdP とのひも付け（day29） ----

// userByIdentity は、Google のアカウント（sub）にひも付いた利用者。メールでは引かない（ステップ3）
func (s *store) userByIdentity(ctx context.Context, provider, subject string) (oapi.Me, error) {
	return scanMe(s.pool.QueryRow(ctx,
		`SELECT `+meColumns+` FROM users WHERE id = (SELECT user_id FROM identities WHERE provider = $1 AND subject = $2)`,
		provider, subject))
}

var (
	errIdentityTaken = errors.New("identity taken")       // その Google のアカウントは、もう別の人にひも付いている
	errHasIdentity   = errors.New("already has identity") // 自分にはもう別の Google のアカウントがひも付いている
	errLastLogin     = errors.New("last login method")    // 外すとログインの手段がなくなる
)

// createUserWithIdentity は、パスワードなしの利用者と、ひも付けを1つのトランザクションで作る
func (s *store) createUserWithIdentity(ctx context.Context, provider, subject, name, displayName, email string, emailVerified bool) (oapi.Me, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return oapi.Me{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	u, err := scanMe(tx.QueryRow(ctx,
		`INSERT INTO users (name, display_name) VALUES ($1, $2) RETURNING `+meColumns, name, displayName))
	if isUnique(err, "users_name_key") {
		return oapi.Me{}, errNameTaken
	}
	if err != nil {
		return oapi.Me{}, err
	}
	_, err = tx.Exec(ctx,
		`INSERT INTO identities (provider, subject, user_id, email, email_verified) VALUES ($1, $2, $3, NULLIF($4, ''), $5)`,
		provider, subject, u.Id, email, emailVerified)
	if isUnique(err, "identities_pkey") {
		return oapi.Me{}, errIdentityTaken // 同じ Google のアカウントで、別の画面から先に登録された
	}
	if err != nil {
		return oapi.Me{}, err
	}
	return u, tx.Commit(ctx)
}

// linkIdentity は、ログインしている人に Google のアカウントをひも付ける。同じひも付けがもうあれば何もしない
func (s *store) linkIdentity(ctx context.Context, userID uuid.UUID, provider, subject, email string, emailVerified bool) error {
	var owner uuid.UUID
	err := s.pool.QueryRow(ctx,
		`INSERT INTO identities (provider, subject, user_id, email, email_verified) VALUES ($1, $2, $3, NULLIF($4, ''), $5)
		 ON CONFLICT (provider, subject) DO UPDATE SET provider = EXCLUDED.provider
		 RETURNING user_id`, provider, subject, userID, email, emailVerified).Scan(&owner)
	if isUnique(err, "identities_user_id_provider_key") {
		return errHasIdentity
	}
	if err != nil {
		return err
	}
	if owner != userID {
		return errIdentityTaken
	}
	return nil
}

// unlinkIdentity は、ひも付けを外す。パスワードがなく、これが最後のログインの手段なら断る
func (s *store) unlinkIdentity(ctx context.Context, userID uuid.UUID, provider string) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM identities WHERE user_id = $1 AND provider = $2
		 AND (EXISTS (SELECT 1 FROM users WHERE id = $1 AND password_hash IS NOT NULL)
		      OR EXISTS (SELECT 1 FROM identities WHERE user_id = $1 AND provider <> $2))`, userID, provider)
	if err != nil || tag.RowsAffected() > 0 {
		return err
	}
	var linked bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM identities WHERE user_id = $1 AND provider = $2)`, userID, provider).Scan(&linked); err != nil {
		return err
	}
	if linked {
		return errLastLogin
	}
	return nil
}

func (s *store) identities(ctx context.Context, userID uuid.UUID) (oapi.Identities, error) {
	out := oapi.Identities{Identities: []oapi.Identity{}}
	if err := s.pool.QueryRow(ctx, `SELECT password_hash IS NOT NULL FROM users WHERE id = $1`, userID).Scan(&out.HasPassword); err != nil {
		return out, err
	}
	rows, err := s.pool.Query(ctx, `SELECT provider, email, created_at FROM identities WHERE user_id = $1 ORDER BY created_at`, userID)
	if err != nil {
		return out, err
	}
	out.Identities, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (oapi.Identity, error) {
		var i oapi.Identity
		err := r.Scan(&i.Provider, &i.Email, &i.CreatedAt)
		i.CreatedAt = i.CreatedAt.UTC()
		return i, err
	})
	return out, err
}

func isUnique(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == constraint
}
