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

// Search は、見ている人に見える投稿を、本文に含まれる語で探す（要約の道具）
func (a *AIPosts) Search(ctx context.Context, viewer uuid.UUID, query, author string, n int) ([]ai.Post, error) {
	like := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(query)
	// 暗号化した本文（day60 ステップ3）は、DB の中では探せない（ILIKE は平文の列にしか当たらない）
	return toAI(collectPosts(ctx, a.Keys)(a.Pool.Query(ctx, postSelect+`
		WHERE `+canSeeSQL+` AND p.body ILIKE '%' || $2 || '%' AND ($3 = '' OR u.name = $3)
		ORDER BY p.id DESC LIMIT $4`, viewer, like, author, n)))
}
