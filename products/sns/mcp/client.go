// SNS の外向けの API（/v2。day27）を、API キーで呼ぶだけの薄い口（day37）。
// DB・Go の core には触らない。外の利用者と同じ道を通るので、見える範囲・回数の制限・キーの取り消しは API 側の決まりのまま効く。
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type keyCtx struct{}

// withKey は、このリクエストだけ別の API キーで呼ぶ（HTTP の時、クライアントが送った Bearer のキー）。
func withKey(ctx context.Context, key string) context.Context {
	return context.WithValue(ctx, keyCtx{}, key)
}

type apiClient struct {
	base string // 例: http://127.0.0.1:8101/v2
	key  string // 既定のキー（stdio。sns_… の read の範囲があればよい）。HTTP では空で、リクエストごとに withKey で渡される
	http *http.Client
	// bearer は、/v2 に送る印を決める（day68 ステップ3）。HTTP の OAuth では、受け取ったトークンを交換した /v2 宛てのもの。nil なら key か withKey
	bearer func(ctx context.Context) (string, error)
}

func newAPIClient(base, key string) *apiClient {
	return &apiClient{
		base: strings.TrimRight(base, "/"),
		key:  key,
		http: &http.Client{Timeout: 10 * time.Second},
	}
}

// apiError は /v2 の Problem Details（RFC 9457）。モデルが次の手を決められるよう、状態・理由・待つ秒数を残す。
type apiError struct {
	Status     int
	Title      string
	Detail     string
	Fields     []string // どの入力がどの決まりに合わなかったか（400）
	RetryAfter string
}

func (e *apiError) Error() string {
	s := fmt.Sprintf("%d %s", e.Status, e.Title)
	if e.Detail != "" {
		s += ": " + e.Detail
	}
	if len(e.Fields) > 0 {
		s += " [" + strings.Join(e.Fields, "; ") + "]"
	}
	if e.RetryAfter != "" {
		s += fmt.Sprintf("（%s 秒待ってからやり直せます）", e.RetryAfter)
	}
	return s
}

// get は GET して、応答の JSON をそのまま返す（形は仕様に任せ、ここでは作り直さない）。
func (c *apiClient) get(ctx context.Context, path string, q url.Values) (json.RawMessage, error) {
	return c.do(ctx, http.MethodGet, path, q, nil)
}

// do は get と、書き込む操作（day37 ステップ6。-write の時だけ使われる）の共通部分。
func (c *apiClient) do(ctx context.Context, method, path string, q url.Values, body any) (json.RawMessage, error) {
	u := c.base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	key := c.key
	if k, ok := ctx.Value(keyCtx{}).(string); ok {
		key = k
	}
	if c.bearer != nil {
		if key, err = c.bearer(ctx); err != nil {
			return nil, err
		}
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("SNS の API に届きません: %w", err)
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		e := &apiError{Status: resp.StatusCode, Title: http.StatusText(resp.StatusCode), RetryAfter: resp.Header.Get("Retry-After")}
		var p struct {
			Title, Detail string
			Errors        []struct{ Field, Code, Message string }
		}
		if json.Unmarshal(out, &p) == nil {
			for _, f := range p.Errors {
				e.Fields = append(e.Fields, f.Field+" ("+f.Code+"): "+f.Message)
			}
			if p.Title != "" {
				e.Title = p.Title
			}
			e.Detail = p.Detail
		}
		return nil, e
	}
	if len(out) == 0 { // 204
		return json.RawMessage(`{"ok":true}`), nil
	}
	return out, nil
}
