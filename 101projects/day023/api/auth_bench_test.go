package main

import (
	"context"
	"os"
	"testing"
	"time"

	"board-api/oapi"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// 「誰か」を調べる部分だけの速さ。HTTP 越し（curl）では Docker の転送のばらつきの方が大きく、差が見えなかった。
// go test -bench . -run ^$ （TEST_DATABASE_URL=postgres://app:app@127.0.0.1:5435/board。docker compose up -d）

var benchCfg = authConfig{jwtSecret: []byte("bench-secret-0123456789abcdef0123"), accessTTL: 5 * time.Minute}

func BenchmarkJWTParse(b *testing.B) {
	tok, err := issueAccessToken(benchCfg, oapi.User{Id: uuid.New(), Name: "alice", Role: oapi.Member})
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := parseAccessToken(benchCfg, tok); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSessionLookup(b *testing.B) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		b.Skip("TEST_DATABASE_URL がない")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		b.Fatal(err)
	}
	defer pool.Close()
	st := &store{pool: pool}
	var name = "bench_" + uuid.NewString()[:8]
	u, err := st.createUser(ctx, name, "$2a$10$abcdefghijklmnopqrstuuabcdefghijklmnopqrstuvwxyz01234")
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, u.Id) }()
	token, hash := newToken()
	if err := st.createSession(ctx, hash, u.Id, time.Now().Add(time.Hour)); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := st.sessionUser(ctx, hashToken(token)); err != nil {
			b.Fatal(err)
		}
	}
}
