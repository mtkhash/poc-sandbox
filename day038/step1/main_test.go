package main

import (
	"testing"
	"time"

	"github.com/pquerna/otp"
	pq "github.com/pquerna/otp/totp"
)

// RFC 6238 付録 B（SHA-1、秘密 "12345678901234567890"、8 桁）
func TestRFC6238(t *testing.T) {
	secret := []byte("12345678901234567890")
	for _, c := range []struct {
		unix int64
		want string
	}{
		{59, "94287082"}, {1111111109, "07081804"}, {1111111111, "14050471"},
		{1234567890, "89005924"}, {2000000000, "69279037"}, {20000000000, "65353130"},
	} {
		if got := totp(secret, c.unix, 30, 8); got != c.want {
			t.Errorf("T=%d: got %s want %s", c.unix, got, c.want)
		}
	}
}

// 公開のライブラリ（pquerna/otp）と、6 桁で 1 万時点ぶん突き合わせる
func TestAgainstLibrary(t *testing.T) {
	secret := []byte("12345678901234567890")
	b32 := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	for i := int64(0); i < 10000; i++ {
		unix := 1_700_000_000 + i*7
		want, err := pq.GenerateCodeCustom(b32, time.Unix(unix, 0), pq.ValidateOpts{Period: 30, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1})
		if err != nil {
			t.Fatal(err)
		}
		if got := totp(secret, unix, 30, 6); got != want {
			t.Fatalf("T=%d: got %s want %s", unix, got, want)
		}
	}
}
