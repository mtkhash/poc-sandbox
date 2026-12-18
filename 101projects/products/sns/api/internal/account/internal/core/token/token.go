// Package token は、使い捨てのトークン（リセット・メールの確認・リフレッシュトークン・API キー）の作り方。
// 32バイトのランダムな値を渡し、DB には SHA-256 だけを置く（DB が漏れても、そのままではトークンとして使えない）。
// すでに DB にある行のハッシュと合わせる必要があるので、形は変えられない
package token

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

// New は、渡す値と、DB に置くハッシュを返す
func New() (string, []byte) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	t := base64.RawURLEncoding.EncodeToString(b)
	return t, Hash(t)
}

func Hash(t string) []byte {
	h := sha256.Sum256([]byte(t))
	return h[:]
}
