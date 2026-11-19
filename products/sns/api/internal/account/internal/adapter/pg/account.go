package pg

import (
	"context"
	"errors"
	"time"

	"sns-api/internal/account/internal/core/account"
	"sns-api/internal/shared/datakey"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Account は、account.Users を満たす。リフレッシュトークンは Sessions（同じ型の別の見せ方ではなく、別の型）
type Account struct {
	Pool *pgxpool.Pool
	Keys *datakey.Keyring // 表示名を暗号化する鍵（day60 ステップ3）。nil なら平文
}

// meColumns は、登録の応答（Me）に返す列。social のプロフィールの列も入る（day36 の論点4）
const meColumns = `id, name, display_name, bio, is_private, created_at`

func scanAccountMe(row pgx.Row, extra ...any) (account.Me, error) {
	var u account.Me
	err := row.Scan(append([]any{&u.ID, &u.Name, &u.DisplayName, &u.Bio, &u.IsPrivate, &u.CreatedAt}, extra...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return account.Me{}, account.ErrNotFound
	}
	u.CreatedAt = u.CreatedAt.UTC()
	return u, err
}

func (a *Account) Create(ctx context.Context, name, displayName, passwordHash string) (account.Me, error) {
	if a.Keys != nil {
		return createSealed(ctx, a.Keys, a.Pool, name, displayName, &passwordHash)
	}
	u, err := scanAccountMe(a.Pool.QueryRow(ctx,
		`INSERT INTO users (name, display_name, password_hash) VALUES ($1, $2, $3) RETURNING `+meColumns,
		name, displayName, passwordHash))
	if isUnique(err, "users_name_key") {
		return account.Me{}, account.ErrNameTaken
	}
	return u, err
}

// createSealed は、表示名を暗号の列にだけ書いて登録する（day60 ステップ3）。鍵は id にひも付くので、id を DB の既定（uuidv7()）でなく
// ここで作り、先に鍵を作ってから INSERT する。平文の表示名は、一瞬も sns の表（と WAL・dump）に入らない
func createSealed(ctx context.Context, keys *datakey.Keyring, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, name, displayName string, passwordHash *string) (account.Me, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return account.Me{}, err
	}
	enc, err := keys.Seal(ctx, id, datakey.FieldDisplayName, displayName)
	if err != nil {
		return account.Me{}, err
	}
	u := account.Me{ID: id, Name: name, DisplayName: displayName}
	err = q.QueryRow(ctx, `INSERT INTO users (id, name, display_name_enc, password_hash) VALUES ($1, $2, $3, $4) RETURNING is_private, created_at`,
		id, name, enc, passwordHash).Scan(&u.IsPrivate, &u.CreatedAt)
	if err != nil {
		_ = keys.Shred(ctx, id) // 名前が取られていた時など。使われない鍵を残さない
		if isUnique(err, "users_name_key") {
			return account.Me{}, account.ErrNameTaken
		}
		return account.Me{}, err
	}
	u.CreatedAt = u.CreatedAt.UTC()
	return u, nil
}

// Generation・ByName・sessionTx.User は、退会を受け付けた人（deleted_at）を、いない人として扱う（day60 ステップ2。消し終わる前でも入口を閉じる）
func (a *Account) Generation(ctx context.Context, id uuid.UUID) (int, error) {
	var gen int
	err := a.Pool.QueryRow(ctx, `SELECT token_generation FROM users WHERE id = $1 AND deleted_at IS NULL`, id).Scan(&gen)
	return gen, err
}

// ByName は、名前から利用者とパスワードのハッシュを引く（パスワードのない人は ""）。いなければ account.ErrNotFound
func (a *Account) ByName(ctx context.Context, name string) (account.User, string, error) {
	var u account.User
	var hash string
	err := a.Pool.QueryRow(ctx, `SELECT id, name, COALESCE(password_hash, '') FROM users WHERE name = $1 AND deleted_at IS NULL`, name).Scan(&u.ID, &u.Name, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return account.User{}, "", account.ErrNotFound
	}
	return u, hash, err
}

// Rehash は、パスワードのハッシュを作り直す（day57 ステップ5。bcrypt → argon2id）。今の値が照合に使った old の時だけ替える。
// 間にパスワードの変更（リセット）が入っていれば、0 行で何もしない（古い平文から作ったハッシュで、新しいパスワードを上書きしない）
func (a *Account) Rehash(ctx context.Context, id uuid.UUID, old, new string) error {
	_, err := a.Pool.Exec(ctx, `UPDATE users SET password_hash = $3 WHERE id = $1 AND password_hash = $2`, id, old, new)
	return err
}

// Sessions は、account.Sessions を満たす
type Sessions struct{ Pool *pgxpool.Pool }

func (s *Sessions) Create(ctx context.Context, tokenHash []byte, userID, family uuid.UUID, expires time.Time) error {
	_, err := s.Pool.Exec(ctx,
		`INSERT INTO refresh_tokens (token_hash, user_id, family, expires_at) VALUES ($1, $2, $3, $4)`,
		tokenHash, userID, family, expires)
	return err
}

func (s *Sessions) RevokeChainOf(ctx context.Context, tokenHash []byte) error {
	_, err := s.Pool.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = now()
		 WHERE family = (SELECT family FROM refresh_tokens WHERE token_hash = $1) AND revoked_at IS NULL`, tokenHash)
	return err
}

func (s *Sessions) Atomically(ctx context.Context, f func(account.SessionTx) error) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := f(&sessionTx{ctx: ctx, tx: tx}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type sessionTx struct {
	ctx context.Context
	tx  pgx.Tx
}

func (t *sessionTx) Find(tokenHash []byte) (account.Refresh, bool, error) {
	var r account.Refresh
	err := t.tx.QueryRow(t.ctx,
		`SELECT user_id, family, used_at IS NOT NULL, revoked_at IS NOT NULL, expires_at
		 FROM refresh_tokens WHERE token_hash = $1 FOR UPDATE`, tokenHash).Scan(&r.UserID, &r.Family, &r.Used, &r.Revoked, &r.Expires)
	if errors.Is(err, pgx.ErrNoRows) {
		return account.Refresh{}, false, nil
	}
	return r, err == nil, err
}

func (t *sessionTx) RevokeChain(family uuid.UUID, now time.Time) error {
	_, err := t.tx.Exec(t.ctx, `UPDATE refresh_tokens SET revoked_at = $2 WHERE family = $1 AND revoked_at IS NULL`, family, now)
	return err
}

func (t *sessionTx) Use(tokenHash []byte, now time.Time) error {
	_, err := t.tx.Exec(t.ctx, `UPDATE refresh_tokens SET used_at = $2 WHERE token_hash = $1`, tokenHash, now)
	return err
}

func (t *sessionTx) Insert(tokenHash []byte, userID, family uuid.UUID, expires time.Time) error {
	_, err := t.tx.Exec(t.ctx, `INSERT INTO refresh_tokens (token_hash, user_id, family, expires_at) VALUES ($1, $2, $3, $4)`, tokenHash, userID, family, expires)
	return err
}

func (t *sessionTx) User(id uuid.UUID) (account.User, error) {
	var u account.User
	err := t.tx.QueryRow(t.ctx, `SELECT id, name FROM users WHERE id = $1 AND deleted_at IS NULL`, id).Scan(&u.ID, &u.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return account.User{}, account.ErrNotFound
	}
	return u, err
}
