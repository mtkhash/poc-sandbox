// ステップ2: 記録した本物の配信（logs/captured.json）を元に、署名を崩した10通りを店の /webhook に送る
// cd shop && (set -a; . ../.env; set +a; go run ./cmd/step2)
package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

func sign(secret string, t int64, body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(m, "%d.", t)
	m.Write(body)
	return hex.EncodeToString(m.Sum(nil))
}

func send(sig string, body []byte) int {
	req, _ := http.NewRequest("POST", "http://localhost:8072/webhook", bytes.NewReader(body))
	if sig != "" {
		req.Header.Set("Stripe-Signature", sig)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return -1
	}
	res.Body.Close()
	return res.StatusCode
}

func main() {
	secret := os.Getenv("STRIPE_WEBHOOK_SECRET")
	raw, err := os.ReadFile("../logs/captured.json")
	if err != nil {
		panic(err)
	}
	var c struct{ Sig, Body string }
	json.Unmarshal(raw, &c)
	body := []byte(c.Body)
	capT, _ := strconv.ParseInt(strings.TrimPrefix(strings.Split(c.Sig, ",")[0], "t="), 10, 64)
	now := time.Now().Unix()
	hdr := func(t int64, v ...string) string { return fmt.Sprintf("t=%d,%s", t, strings.Join(v, ",")) }

	tampered := bytes.Clone(body)
	tampered[len(tampered)/2] ^= 1 // 真ん中の1バイトの最下位ビットを変える
	var anyv any
	json.Unmarshal(body, &anyv)
	rewritten, _ := json.Marshal(anyv) // 中身は同じ。空白・欄の順・エスケープが変わる

	cases := []struct {
		name string
		sig  string
		body []byte
	}{
		{"a 今の t で正しく署名", hdr(now, "v1="+sign(secret, now, body)), body},
		{"b 本文の1バイトを変える", hdr(now, "v1="+sign(secret, now, body)), tampered},
		{"c JSON を読んで書き直す", hdr(now, "v1="+sign(secret, now, body)), rewritten},
		{"d 301秒前の t で正しく署名", hdr(now-301, "v1="+sign(secret, now-301, body)), body},
		{fmt.Sprintf("e 本物の配信をそのまま（%d秒後）", now-capT), c.Sig, body},
		{"f 別の whsec で署名", hdr(now, "v1="+sign("whsec_other0000000000000000000000", now, body)), body},
		{"g ヘッダーなし", "", body},
		{"h v1 を2つ（偽・正）", hdr(now, "v1="+strings.Repeat("0", 64), "v1="+sign(secret, now, body)), body},
		{"i 301秒先の t で正しく署名", hdr(now+301, "v1="+sign(secret, now+301, body)), body},
		{"j v0 だけで正しく署名", hdr(now, "v0="+sign(secret, now, body)), body},
	}
	fmt.Printf("本文 %d B → 書き直すと %d B、1バイト変えた本文は元と違う: %v\n", len(body), len(rewritten), !bytes.Equal(body, tampered))
	for _, k := range cases {
		fmt.Printf("%-40s %d\n", k.name, send(k.sig, k.body))
	}
}
