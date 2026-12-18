package httpapi

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"sns-api/internal/social/internal/adapter/s3"
	"sns-api/internal/social/internal/core/media"
	"sns-api/internal/social/internal/core/post"

	"github.com/google/uuid"
)

// タイムライン 1 ページ（20 件）を応答の形にして JSON にする手間。画像なしと、4枚ずつ（URL 160 個）を比べる（day55 ステップ6）
func benchPage(n int) post.Page[post.Post] {
	var pg post.Page[post.Post]
	for range 20 {
		p := post.Post{ID: uuid.Must(uuid.NewV7()), Body: "day55 のベンチマーク", CreatedAt: time.Now(), Author: post.Author{Name: "a", DisplayName: "a"}}
		for range n {
			p.Media = append(p.Media, post.Media{ID: uuid.Must(uuid.NewV7()), Owner: uuid.Must(uuid.NewV7()), ContentType: "image/jpeg", Width: 2048, Height: 1536})
		}
		pg.Items = append(pg.Items, p)
	}
	return pg
}

func BenchmarkTimelinePage(b *testing.B) {
	store := s3.New(s3.Config{Endpoint: "http://127.0.0.1:1", PublicEndpoint: "http://localhost:9100", Region: "us-east-1",
		AccessKey: "k", SecretKey: "s", Incoming: "sns-incoming", Media: "sns-media"})
	h := &PostAPI{Media: &media.Service{Storage: store, Now: time.Now, URLWindow: time.Hour, URLTTL: 2 * time.Hour}}
	for _, c := range []struct {
		name string
		n    int
	}{{"画像なし", 0}, {"4枚ずつ", 4}} {
		pg := benchPage(c.n)
		b.Run(c.name+"/応答の形", func(b *testing.B) {
			for b.Loop() {
				if _, err := h.toPosts(context.Background(), pg); err != nil {
					b.Fatal(err)
				}
			}
		})
		items, _ := h.toPosts(context.Background(), pg)
		b.Run(c.name+"/JSON", func(b *testing.B) {
			for b.Loop() {
				if _, err := json.Marshal(items); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
