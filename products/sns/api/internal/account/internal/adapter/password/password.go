// Package password は、パスワードの bcrypt でのハッシュと照合（day23・day31 ステップ3）。day35 で adapter に移した。
// account.Passwords・reset.Passwords を満たす
package password

import (
	"context"
	"errors"

	"sns-api/internal/account/internal/core/account"

	"golang.org/x/crypto/bcrypt"
	"golang.org/x/text/unicode/norm"
)

const cost = 10

// dummyHash は、いない名前でも bcrypt を1回まわすためのハッシュ（まわさないと、登録された名前が時間で分かる。day23 のステップ1）
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy-password-for-timing"), cost)

// normalize は、Unicode の NFC にそろえる（day31 ステップ3。NIST SP 800-63B-4）。
// 「が」を1文字（U+304C）で打つ端末と、「か」＋濁点（U+304B U+3099）で打つ端末があり、見た目が同じでもバイトが違うと bcrypt は別物として扱う
func normalize(pw string) string { return norm.NFC.String(pw) }

// Bcrypt は、名前から利用者とハッシュを引く口（ByName）を使って、パスワードを確かめる
type Bcrypt struct {
	// ByName は、いなければ account.ErrNotFound。パスワードのない人（Google だけで登録）は hash が ""
	ByName func(ctx context.Context, name string) (u account.User, hash string, err error)
}

// Hash は、72バイトを超えると account.ErrPasswordTooLong
func (Bcrypt) Hash(pw string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(normalize(pw)), cost)
	if errors.Is(err, bcrypt.ErrPasswordTooLong) {
		return "", account.ErrPasswordTooLong
	}
	return string(h), err
}

func (b Bcrypt) Check(ctx context.Context, name, pw string) (account.User, bool, error) {
	u, hash, err := b.ByName(ctx, name)
	if errors.Is(err, account.ErrNotFound) {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(pw))
		return account.User{}, false, nil
	}
	if err != nil {
		return account.User{}, false, err
	}
	if hash == "" { // Google だけで登録した人（day29）。パスワードがないので、いない名前と同じに扱う
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(pw))
		return account.User{}, false, nil
	}
	return u, bcrypt.CompareHashAndPassword([]byte(hash), []byte(normalize(pw))) == nil, nil
}
