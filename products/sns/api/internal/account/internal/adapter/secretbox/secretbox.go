// Package secretbox は、TOTP の秘密を AES-256-GCM で暗号化する（day38）。mfa.Box を満たす。
// 先頭に 12 バイトの nonce を付ける。鍵が変わると開けなくなる（鍵を替える時は、開けて入れ直す）
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
)

type Box struct{ aead cipher.AEAD }

// New は、32 バイトの鍵から作る
func New(key []byte) (*Box, error) {
	if len(key) != 32 {
		return nil, errors.New("secretbox: 鍵は 32 バイト")
	}
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(b)
	return &Box{aead: g}, err
}

func (b *Box) Seal(plain []byte) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return b.aead.Seal(nonce, nonce, plain, nil), nil
}

func (b *Box) Open(enc []byte) ([]byte, error) {
	n := b.aead.NonceSize()
	if len(enc) < n {
		return nil, errors.New("secretbox: 短すぎる")
	}
	return b.aead.Open(nil, enc[:n], enc[n:], nil)
}
