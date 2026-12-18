// Package nextjs は、データが変わった時に BFF（Next.js）へ「この札（タグ）の作り置きを消して」と知らせる（ステップ5）。day35 で adapter に移した。
// BFF を通らない変更（Go を直接呼ぶ・ほかのクライアント・管理の作業）でも、BFF の作り置きが古いまま残らないようにする。
// 知らせは待たずに送る（失敗しても書き込みは成功させる）。届かなかった時は、BFF の作り置きの寿命（cacheLife）で古さが止まる。
// ctx は、元のリクエストのトレースの続きとして送るため（day26 ステップ3）。取り消しは引き継がない（応答を返した後も送り切る）
package nextjs

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"
)

type Notifier struct {
	URL    string // 例: http://web:3000/api/revalidate。空なら知らせない
	Secret string // BFF と共有する値。Authorization: Bearer に付ける
	Client *http.Client
}

// Invalidate は、users の利用者と posts の投稿の一覧の作り置きを消してもらう
func (n *Notifier) Invalidate(ctx context.Context, users, posts []string) {
	if n == nil || n.URL == "" {
		return
	}
	tags := make([]string, 0, len(users)+len(posts))
	for _, u := range users {
		tags = append(tags, "user:"+u)
	}
	for _, p := range posts {
		tags = append(tags, "posts:"+p)
	}
	if len(tags) == 0 {
		return
	}
	body, _ := json.Marshal(map[string][]string{"tags": tags})
	go func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, n.URL, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+n.Secret)
		res, err := n.Client.Do(req)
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
