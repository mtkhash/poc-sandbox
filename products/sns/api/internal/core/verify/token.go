package verify

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

// newToken は 32バイトのランダムな値。DB には SHA-256 だけを置く（auth.go の newToken・hashToken と同じ形。すでにある行と合わせる）
func newToken() (string, []byte) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	t := base64.RawURLEncoding.EncodeToString(b)
	return t, hashToken(t)
}

func hashToken(t string) []byte {
	h := sha256.Sum256([]byte(t))
	return h[:]
}
