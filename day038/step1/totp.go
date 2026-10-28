package main

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/binary"
	"fmt"
)

// hotp は RFC 4226。カウンターを 8 バイトの大きい順にして HMAC-SHA1 し、末尾 4 ビットを位置に、31 ビットを取り出して 10^digits で割った余り
func hotp(secret []byte, counter uint64, digits int) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	m := hmac.New(sha1.New, secret)
	m.Write(msg[:])
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	code := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	mod := uint32(1)
	for i := 0; i < digits; i++ {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", digits, code%mod)
}

// totp は RFC 6238。カウンターは「UNIX 時刻 ÷ 30 秒」の商
func totp(secret []byte, unix int64, step int64, digits int) string {
	return hotp(secret, uint64(unix/step), digits)
}
