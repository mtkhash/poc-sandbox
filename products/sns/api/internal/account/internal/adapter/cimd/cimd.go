// Package cimd は、CIMD（Client ID Metadata Document）の文書を取ってくる（day68 ステップ2）。client_id は、クライアントが
// 自分のドメインで出す JSON の URL。AS が利用者の代わりに外へ取りに行くので、SSRF（内側のアドレスを叩かせる）を止める（day55 の画像と同じ心配）
package cimd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"syscall"
	"time"

	"sns-api/internal/account/internal/core/oauth"
)

const (
	maxBytes = 5 << 10 // 文書の上限。仕様の例（数百バイト）より十分大きく、溜め込ませない大きさ
	timeout  = 3 * time.Second
	cacheFor = 5 * time.Minute // 文書の覚え。HTTP の Cache-Control は見ず、一律にする（短いので、文書を直したクライアントも数分で効く）
)

var errPrivate = errors.New("内側のアドレスには取りに行きません")

// Fetcher は oauth.Documents を満たす。AllowPrivate は LAB_OAUTH_CIMD_LOCAL（手元の試しで host.docker.internal などを許す）
type Fetcher struct {
	client *http.Client
	mu     sync.Mutex
	cache  map[string]cached
}

type cached struct {
	doc oauth.Document
	at  time.Time
}

func New(allowPrivate bool) *Fetcher {
	d := &net.Dialer{Timeout: timeout}
	if !allowPrivate {
		// 名前を引いた後、つなぐ直前の IP で見る（引いた時と別の IP に変える DNS rebinding も、ここで止まる）
		d.Control = func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil || !public(ap.Addr()) {
				return errPrivate
			}
			return nil
		}
	}
	tr := &http.Transport{DialContext: d.DialContext, Proxy: nil, TLSHandshakeTimeout: timeout, ResponseHeaderTimeout: timeout}
	return &Fetcher{
		client: &http.Client{Transport: tr, Timeout: timeout,
			// リダイレクトは追わない（外の URL から内側へ回されるのを止める）
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		cache: map[string]cached{},
	}
}

func public(a netip.Addr) bool {
	a = a.Unmap()
	cgnat := netip.MustParsePrefix("100.64.0.0/10")
	return a.IsGlobalUnicast() && !a.IsPrivate() && !a.IsLoopback() && !a.IsLinkLocalUnicast() && !cgnat.Contains(a)
}

func (f *Fetcher) Fetch(ctx context.Context, u string) (oauth.Document, error) {
	f.mu.Lock()
	c, ok := f.cache[u]
	f.mu.Unlock()
	if ok && time.Since(c.at) < cacheFor {
		return c.doc, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return oauth.Document{}, err
	}
	req.Header.Set("Accept", "application/json")
	res, err := f.client.Do(req)
	if err != nil {
		if errors.Is(err, errPrivate) {
			return oauth.Document{}, errPrivate
		}
		return oauth.Document{}, fmt.Errorf("取れません: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return oauth.Document{}, fmt.Errorf("状態 %d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBytes+1))
	if err != nil {
		return oauth.Document{}, err
	}
	if len(body) > maxBytes {
		return oauth.Document{}, fmt.Errorf("%d バイトより大きい", maxBytes)
	}
	var d struct {
		ClientID     string   `json:"client_id"`
		ClientName   string   `json:"client_name"`
		RedirectURIs []string `json:"redirect_uris"`
	}
	if err := json.Unmarshal(body, &d); err != nil {
		return oauth.Document{}, errors.New("JSON が読めません")
	}
	doc := oauth.Document{ClientID: d.ClientID, ClientName: d.ClientName, RedirectURIs: d.RedirectURIs}
	f.mu.Lock()
	f.cache[u] = cached{doc, time.Now()}
	f.mu.Unlock()
	return doc, nil
}
