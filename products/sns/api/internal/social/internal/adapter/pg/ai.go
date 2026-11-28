package pg

import (
	"context"
	"strings"

	"sns-api/internal/shared/datakey"
	"sns-api/internal/social/internal/core/ai"
	"sns-api/internal/social/internal/core/post"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AIPosts は、ai.Posts を満たす。AI に見せる投稿も、ほかの操作と同じ canSeeSQL を通す
type AIPosts struct {
	Pool *pgxpool.Pool
	Keys *datakey.Keyring // day60 ステップ3
}

func toAI(posts []post.Post, err error) ([]ai.Post, error) {
	if err != nil {
		return nil, err
	}
	out := make([]ai.Post, len(posts))
	for i, p := range posts {
		out[i] = ai.Post{ID: p.ID, Author: p.Author.Name, CreatedAt: p.CreatedAt, Body: p.Body}
	}
	return out, nil
}

// Timeline は、その人のタイムラインの新しい方から n 件
func (a *AIPosts) Timeline(ctx context.Context, viewer uuid.UUID, n int) ([]ai.Post, error) {
	return toAI((&Post{Pool: a.Pool, Keys: a.Keys}).Timeline(ctx, viewer, n-1, nil))
}

// searchScan は、検索で開いて確かめる投稿の上限（day66 ステップ2）。新しい方からこの件数までに当たらなければ、見つからない扱い
const searchScan = 500

// Search は、見ている人に見える投稿を、本文に含まれる語で探す（要約の道具）。
// 本文は day60 ステップ3 から暗号の列にあり、DB の ILIKE では当たらない（day66 ステップ1 の eval で、問いの場面が毎回「見つからない」になって分かった）。
// 見える投稿を新しい方から searchScan 件まで取り、Go で開いてから語で絞る（day66 ステップ2）
func (a *AIPosts) Search(ctx context.Context, viewer uuid.UUID, query, author string, n int) ([]ai.Post, error) {
	posts, err := collectPosts(ctx, a.Keys)(a.Pool.Query(ctx, postSelect+`
		WHERE `+canSeeSQL+` AND `+shownSQL+` AND ($2 = '' OR u.name = $2)
		ORDER BY p.id DESC LIMIT $3`, viewer, author, searchScan))
	if err != nil {
		return nil, err
	}
	q := strings.ToLower(query)
	hits := posts[:0]
	for _, p := range posts {
		if strings.Contains(strings.ToLower(p.Body), q) {
			hits = append(hits, p)
			if len(hits) == n {
				break
			}
		}
	}
	return toAI(hits, nil)
}
