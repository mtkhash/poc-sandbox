package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"
)

// Storeの実装が満たすべき振る舞い。メモリ版とPostgreSQL版の両方で同じテストを流す
func testStore(t *testing.T, newStore func(t *testing.T) Store) {
	ctx := context.Background()

	t.Run("create and resolve counts clicks", func(t *testing.T) {
		s := newStore(t)
		l, err := s.Create(ctx, "abc123", "https://example.com", nil)
		if err != nil {
			t.Fatal(err)
		}
		if l.Code != "abc123" || l.URL != "https://example.com" || l.Clicks != 0 || l.CreatedAt.IsZero() || l.ExpiresAt != nil {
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
		if _, err := s.Create(ctx, "dup", "https://example.com/1", nil); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Create(ctx, "dup", "https://example.com/2", nil); !errors.Is(err, ErrCodeDuplicate) {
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
			if _, err := s.Create(ctx, code, "https://example.com/"+code, nil); err != nil {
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
		if _, err := s.Create(ctx, "gone", "https://example.com", nil); err != nil {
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

	t.Run("expired link is not resolved but still listed", func(t *testing.T) {
		s := newStore(t)
		past := time.Now().Add(-time.Minute).UTC()
		future := time.Now().Add(time.Hour).UTC()
		if _, err := s.Create(ctx, "old", "https://example.com/old", &past); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Create(ctx, "new", "https://example.com/new", &future); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Resolve(ctx, "old"); !errors.Is(err, ErrNotFound) {
			t.Errorf("Resolve(old) err = %v, want ErrNotFound", err)
		}
		if url, err := s.Resolve(ctx, "new"); err != nil || url != "https://example.com/new" {
			t.Errorf("Resolve(new) = %q, %v", url, err)
		}
		links, err := s.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		// 消すのはバッチの仕事なので、期限切れでも一覧には残る。
		// PostgreSQLの時刻はマイクロ秒まで、メモリ版はナノ秒のまま持つので、両方をマイクロ秒にそろえて比べる
		// （macOSは時計がマイクロ秒単位なので手元では一致してしまい、Linux（CI）でだけ落ちた）
		if len(links) != 2 || links[1].Code != "old" || links[1].ExpiresAt == nil ||
			!links[1].ExpiresAt.Truncate(time.Microsecond).Equal(past.Truncate(time.Microsecond)) {
			t.Errorf("links = %+v, want old with expiresAt %v", links, past)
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

	t.Run("advisory lock is taken by only one at a time", func(t *testing.T) {
		ctx := context.Background()
		locked, unlock, err := tryAdvisoryLock(ctx, pool, cleanupLockKey)
		if err != nil || !locked {
			t.Fatalf("first tryAdvisoryLock = %v, %v, want locked", locked, err)
		}
		// プールの別の接続から取りにいくと、取れない（同じ接続だと、同じセッションなので取れてしまう）
		if locked2, _, err := tryAdvisoryLock(ctx, pool, cleanupLockKey); err != nil || locked2 {
			t.Errorf("second tryAdvisoryLock = %v, %v, want not locked", locked2, err)
		}
		unlock()
		locked3, unlock3, err := tryAdvisoryLock(ctx, pool, cleanupLockKey)
		if err != nil || !locked3 {
			t.Fatalf("tryAdvisoryLock after unlock = %v, %v, want locked", locked3, err)
		}
		unlock3()
	})

	// 区切らない（0）・1件ずつ・まとめて1回で終わる大きさ、のどれでも同じ結果になること
	for _, batchSize := range []int{0, 1, 1000} {
		t.Run(fmt.Sprintf("DeleteExpired removes only expired links (batch %d)", batchSize), func(t *testing.T) {
			ctx := context.Background()
			if _, err := pool.Exec(ctx, `TRUNCATE links`); err != nil {
				t.Fatal(err)
			}
			s := NewPostgresStore(pool)
			past := time.Now().Add(-time.Minute)
			future := time.Now().Add(time.Hour)
			for code, exp := range map[string]*time.Time{"expired1": &past, "expired2": &past, "expired3": &past, "future": &future, "forever": nil} {
				if _, err := s.Create(ctx, code, "https://example.com/"+code, exp); err != nil {
					t.Fatal(err)
				}
			}
			n, err := s.DeleteExpired(ctx, batchSize)
			if err != nil || n != 3 {
				t.Fatalf("DeleteExpired = %d, %v, want 3", n, err)
			}
			// 2回目は消すものがない（冪等）
			if n, err := s.DeleteExpired(ctx, batchSize); err != nil || n != 0 {
				t.Errorf("second DeleteExpired = %d, %v, want 0", n, err)
			}
			links, err := s.List(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if len(links) != 2 {
				t.Errorf("links = %+v, want future and forever", links)
			}
		})
	}
}
