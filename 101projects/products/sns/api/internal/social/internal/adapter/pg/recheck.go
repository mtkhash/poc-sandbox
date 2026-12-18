package pg

import (
	"context"
	"time"

	"sns-api/internal/social/internal/core/post"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Claim は、unchecked の行を借りる（day67 ステップ3）。SKIP LOCKED なので、同時に回る台は別の行を取る。
// 借りた印（lease_until）を書いたらすぐコミットし、判定を待つ間は接続もロックも持たない。本文は書いた人の鍵で開く
func (p *Post) Claim(ctx context.Context, n int, lease time.Duration, max int) ([]post.Pending, error) {
	rows, err := p.Pool.Query(ctx, `
		WITH c AS (
		  UPDATE moderations SET lease_until = now() + make_interval(secs => $2), attempts = attempts + 1
		  WHERE post_id IN (
		    SELECT post_id FROM moderations
		    WHERE verdict = 'unchecked' AND attempts < $3 AND (lease_until IS NULL OR lease_until < now())
		    ORDER BY created_at LIMIT $1 FOR UPDATE SKIP LOCKED)
		  RETURNING post_id, attempts)
		SELECT p.id, p.author_id, u.name, p.body, p.body_enc, c.attempts
		FROM c JOIN posts p ON p.id = c.post_id JOIN users u ON u.id = p.author_id
		ORDER BY p.id`, n, lease.Seconds(), max)
	if err != nil {
		return nil, err
	}
	type sealed struct {
		post.Pending
		author uuid.UUID
		body   *string
		enc    []byte
	}
	ss, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (sealed, error) {
		var s sealed
		return s, r.Scan(&s.PostID, &s.author, &s.Author, &s.body, &s.enc, &s.Attempts)
	})
	if err != nil || len(ss) == 0 {
		return nil, err
	}
	ids := make([]uuid.UUID, len(ss))
	for i, s := range ss {
		ids[i] = s.author
	}
	set, err := p.Keys.Get(ctx, ids...)
	if err != nil {
		return nil, err
	}
	out := make([]post.Pending, len(ss))
	for i, s := range ss {
		out[i] = s.Pending
		out[i].Body = set.Text(s.author, fieldBody, s.body, s.enc, goneBody)
	}
	return out, nil
}

// Save は、判定し直した結果を書く。まだ unchecked の時だけ（期限が切れて2台が判定しても、書くのは先の1台）。block なら投稿を隠す
func (p *Post) Save(ctx context.Context, id uuid.UUID, mod post.Moderation) (bool, error) {
	categories := mod.Categories
	if categories == nil {
		categories = []string{}
	}
	var saved bool
	err := pgx.BeginFunc(ctx, p.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE moderations SET verdict = $2, categories = $3, reason = $4, model = $5, lease_until = NULL, checked_at = now()
			WHERE post_id = $1 AND verdict = 'unchecked'`, id, mod.Verdict, categories, mod.Reason, mod.Model)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		saved = true
		if mod.Verdict != "block" {
			return nil
		}
		_, err = tx.Exec(ctx, `UPDATE posts SET hidden_at = now() WHERE id = $1`, id)
		return err
	})
	return saved, err
}
