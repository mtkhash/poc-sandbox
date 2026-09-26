package main

import (
	"context"
	"errors"
	"os"
	"testing"
)

// Storeの実装が満たすべき振る舞い。メモリ版とPostgreSQL版の両方で同じテストを流す
func testStore(t *testing.T, newStore func(t *testing.T) Store) {
	ctx := context.Background()

	t.Run("create and resolve counts clicks", func(t *testing.T) {
		s := newStore(t)
		l, err := s.Create(ctx, "abc123", "https://example.com")
		if err != nil {
			t.Fatal(err)
		}
		if l.Code != "abc123" || l.URL != "https://example.com" || l.Clicks != 0 || l.CreatedAt.IsZero() {
			t.Errorf("created = %+v", l)
		}
		for range 2 {
			url, err := s.Resolve(ctx, "abc123")
			if err != nil || url != "https://example.com" {
				t.Fatalf("Resolve = %q, %v", url, err)
			}
		}
		links, err := s.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(links) != 1 || links[0].Clicks != 2 {
			t.Errorf("links = %+v, want 1 link with 2 clicks", links)
		}
	})

	t.Run("duplicate code", func(t *testing.T) {
		s := newStore(t)
		if _, err := s.Create(ctx, "dup", "https://example.com/1"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Create(ctx, "dup", "https://example.com/2"); !errors.Is(err, ErrCodeDuplicate) {
			t.Errorf("err = %v, want ErrCodeDuplicate", err)
		}
	})

	t.Run("list is newest first and empty is not nil", func(t *testing.T) {
		s := newStore(t)
		links, err := s.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		// nilだとJSONが [] ではなく null になり、フロントで扱いにくい
		if links == nil {
			t.Error("List on empty store returned nil, want empty slice")
		}
		for _, code := range []string{"first", "second", "third"} {
			if _, err := s.Create(ctx, code, "https://example.com/"+code); err != nil {
				t.Fatal(err)
			}
		}
		links, err = s.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, l := range links {
			got = append(got, l.Code)
		}
		if len(got) != 3 || got[0] != "third" || got[1] != "second" || got[2] != "first" {
			t.Errorf("order = %v, want [third second first]", got)
		}
	})

	t.Run("delete and not found", func(t *testing.T) {
		s := newStore(t)
		if _, err := s.Create(ctx, "gone", "https://example.com"); err != nil {
			t.Fatal(err)
		}
		if err := s.Delete(ctx, "gone"); err != nil {
			t.Fatal(err)
		}
		if err := s.Delete(ctx, "gone"); !errors.Is(err, ErrNotFound) {
			t.Errorf("second Delete err = %v, want ErrNotFound", err)
		}
		if _, err := s.Resolve(ctx, "gone"); !errors.Is(err, ErrNotFound) {
			t.Errorf("Resolve err = %v, want ErrNotFound", err)
		}
	})
}

func TestMemoryStore(t *testing.T) {
	testStore(t, func(*testing.T) Store { return NewMemoryStore() })
}

// TEST_DATABASE_URL があるときだけ実行する（例: compose.yaml のdbを起動して
// TEST_DATABASE_URL=postgres://app:app@localhost:5432/shortener go test ./...）
func TestPostgresStore(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL が未設定のためスキップ")
	}
	pool, err := connectDB(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	testStore(t, func(t *testing.T) Store {
		// サブテストごとに空の状態から始める（実データが消えるので本番用のDBには向けないこと）
		if _, err := pool.Exec(context.Background(), `TRUNCATE links`); err != nil {
			t.Fatal(err)
		}
		return NewPostgresStore(pool)
	})
}
