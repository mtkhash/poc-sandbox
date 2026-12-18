package mfa

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/binary"
	"fmt"
)

// hotp は RFC 4226、totp はそのカウンターを「UNIX 時刻 ÷ 30 秒の商」にしたもの（RFC 6238）。
// day38 ステップ1 で、RFC 6238 付録 B の 6 点と pquerna/otp の 1 万時点に合わせた同じ式。標準ライブラリだけ
const (
	period = 30
	digits = 6
)

func hotp(secret []byte, counter uint64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	m := hmac.New(sha1.New, secret)
	m.Write(msg[:])
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	code := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%0*d", digits, code%1_000_000)
}

func totp(secret []byte, step int64) string { return hotp(secret, uint64(step)) }
