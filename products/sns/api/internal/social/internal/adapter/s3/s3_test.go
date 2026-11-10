package s3_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"sns-api/internal/social/internal/adapter/s3"
)

// どこにもつながらない宛先（127.0.0.1:1）でも署名できる = 署名にストレージへの往復は要らない（day55 ステップ1）
func unreachable() *s3.Store {
	return s3.New(s3.Config{
		Endpoint: "http://127.0.0.1:1", PublicEndpoint: "http://127.0.0.1:1", Region: "us-east-1",
		AccessKey: "k", SecretKey: "s", Incoming: "sns-incoming",
	})
}

func TestPresignWithoutStorage(t *testing.T) {
	st := unreachable()
	put, err := st.PresignPut(context.Background(), "u/1", "image/jpeg", 100, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(put.URL, "X-Amz-Signature=") || put.Headers["Content-Type"] != "image/jpeg" {
		t.Fatalf("PUT: %+v", put)
	}
	post, err := st.PresignPost(context.Background(), "u/1", "image/jpeg", 100, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if post.Fields["policy"] == "" || post.Fields["key"] != "u/1" {
		t.Fatalf("POST: %+v", post)
	}
}

func BenchmarkPresignPut(b *testing.B) {
	st := unreachable()
	for b.Loop() {
		if _, err := st.PresignPut(context.Background(), "u/1", "image/jpeg", 100, time.Minute); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPresignPost(b *testing.B) {
	st := unreachable()
	for b.Loop() {
		if _, err := st.PresignPost(context.Background(), "u/1", "image/jpeg", 100, time.Minute); err != nil {
			b.Fatal(err)
		}
	}
}

// 同じ署名の時刻なら同じ URL、区切りが変われば違う URL（ステップ6）
func TestPresignGetSameWithinWindow(t *testing.T) {
	st := unreachable()
	at := time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC)
	a, _ := st.PresignGet(context.Background(), "u/1/display.jpg", at, 2*time.Hour)
	b, _ := st.PresignGet(context.Background(), "u/1/display.jpg", at, 2*time.Hour)
	c, _ := st.PresignGet(context.Background(), "u/1/display.jpg", at.Add(time.Hour), 2*time.Hour)
	if a != b || a == c || !strings.Contains(a, "response-cache-control=") {
		t.Fatalf("a=%s\nb=%s\nc=%s", a, b, c)
	}
}

func BenchmarkPresignGet(b *testing.B) {
	st := unreachable()
	at := time.Now().Truncate(time.Hour)
	for b.Loop() {
		if _, err := st.PresignGet(context.Background(), "u/1/display.jpg", at, 2*time.Hour); err != nil {
			b.Fatal(err)
		}
	}
}
