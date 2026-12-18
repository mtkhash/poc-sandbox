// Package hibp は、漏えい済みのパスワードを断る（day31 ステップ3）。day35 で adapter に移した。Have I Been Pwned の Pwned Passwords（キーなし・回数の上限なし）。
// パスワードそのものは送らない。SHA-1 の先頭5文字だけを送り、同じ先頭を持つ約800〜1000件の残りの35文字を受け取って、手元で照らす（k-匿名性）
package hibp

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"
)

// Checker は、account.Pwned・reset.Pwned を満たす
type Checker struct {
	Base   string // https://api.pwnedpasswords.com
	Client *http.Client
}

// Count は、そのパスワードが漏えいのデータに出た回数（0 なら見つからない）。パスワードは NFC にそろえてから照らす
func (p *Checker) Count(ctx context.Context, pw string) (int, error) {
	pw = norm.NFC.String(pw)
	// SHA-1 は Pwned Passwords の決まり（範囲の検索の鍵）。署名や保存には使わないので、Semgrep の弱い暗号の指摘はこの行だけ除く（day31）
	sum := sha1.Sum([]byte(pw)) // nosemgrep: go.lang.security.audit.crypto.use_of_weak_crypto.use-of-sha1
	h := strings.ToUpper(hex.EncodeToString(sum[:]))
	prefix, suffix := h[:5], h[5:]

	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.Base+"/range/"+prefix, nil)
	if err != nil {
		return 0, err
	}
	// 応答の大きさがいつも 800〜1000 行になるよう、数が 0 の偽の行を混ぜてもらう（TLS の上からでも、大きさで先頭5文字を絞られないように）
	req.Header.Set("Add-Padding", "true")
	res, err := p.Client.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("pwned passwords: %s", res.Status)
	}
	sc := bufio.NewScanner(res.Body)
	for sc.Scan() {
		s, n, ok := strings.Cut(strings.TrimSpace(sc.Text()), ":")
		if ok && s == suffix {
			return strconv.Atoi(n) // 偽の行は 0 なので、当たっても 0 を返す
		}
	}
	return 0, sc.Err()
}
