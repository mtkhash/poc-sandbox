package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"
)

// notifier は、データが変わった時に BFF へ「この札（タグ）の作り置きを消して」と知らせる（ステップ5）。
// BFF を通らない変更（Go を直接呼ぶ・ほかのクライアント・管理の作業）でも、BFF の作り置きが古いまま残らないようにする。
// 知らせは待たずに送る（失敗しても書き込みは成功させる）。届かなかった時は、BFF の作り置きの寿命（cacheLife）で古さが止まる。
// ctx は、元のリクエストのトレースの続きとして送るため（day26 ステップ3）。取り消しは引き継がない（応答を返した後も送り切る）
type notifier struct {
	url    string // 例: http://web:3000/api/revalidate。空なら知らせない
	secret string // BFF と共有する値。Authorization: Bearer に付ける
	client *http.Client
}

func (n *notifier) tags(ctx context.Context, tags ...string) {
	if n == nil || n.url == "" {
		return
	}
	body, _ := json.Marshal(map[string][]string{"tags": tags})
	go func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, n.url, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+n.secret)
		res, err := n.client.Do(req)
		if err != nil {
			slog.WarnContext(ctx, "BFF に知らせられませんでした", "tags", tags, "err", err)
			return
		}
		res.Body.Close()
		if res.StatusCode != http.StatusOK {
			slog.WarnContext(ctx, "BFF が知らせを受け付けませんでした", "tags", tags, "status", res.StatusCode)
		}
	}()
}

func userTag(name string) string  { return "user:" + name }
func postsTag(name string) string { return "posts:" + name }
