package graph

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/mtkhash/poc-sandbox/day070/api/graph/model"
	"github.com/mtkhash/poc-sandbox/day070/api/store"
	"github.com/vikstrous/dataloadgen"
)

// DataLoader（day70 ステップ3）。リクエストごとに作って ctx に入れる（使い回すと、別の人の結果や消した投稿が混ざる）。
// 計測のため、ヘッダー x-loader が付いた時だけ使う。値は "on"（既定の wait 16ms）か、"2ms" のような wait。

type commentsKey struct {
	PostID uuid.UUID
	First  int // ページの大きさ。キーに入れないと、first の違う呼び出しが同じ値を受け取る
}

type commentsPage struct {
	Items []*model.Comment
	More  bool
}

type Loaders struct {
	PostByID       *dataloadgen.Loader[uuid.UUID, *model.Post]
	CommentsByPost *dataloadgen.Loader[commentsKey, commentsPage]
}

type loadersKey struct{}

func newLoaders(s *store.Store, wait time.Duration) *Loaders {
	opt := dataloadgen.WithWait(wait)
	return &Loaders{
		PostByID: dataloadgen.NewMappedLoader(func(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]*model.Post, error) {
			return s.PostsByIDs(ctx, ids)
		}, opt),
		CommentsByPost: dataloadgen.NewMappedLoader(func(ctx context.Context, keys []commentsKey) (map[commentsKey]commentsPage, error) {
			// first の最大＋1件（次があるかを見る1件）を投稿ごとに取り、キーごとに切る
			ids, maxFirst := make([]uuid.UUID, len(keys)), 0
			for i, k := range keys {
				ids[i] = k.PostID
				maxFirst = max(maxFirst, k.First)
			}
			byPost, err := s.CommentsByPostIDs(ctx, ids, maxFirst+1)
			if err != nil {
				return nil, err
			}
			m := make(map[commentsKey]commentsPage, len(keys))
			for _, k := range keys {
				cs := byPost[k.PostID]
				if len(cs) > k.First {
					m[k] = commentsPage{Items: cs[:k.First], More: true}
				} else {
					m[k] = commentsPage{Items: cs}
				}
			}
			return m, nil
		}, opt),
	}
}

func loadersFrom(ctx context.Context) *Loaders {
	l, _ := ctx.Value(loadersKey{}).(*Loaders)
	return l
}

// LoaderMiddleware は x-loader が付いたリクエストに、そのリクエスト専用の Loaders を入れる
func LoaderMiddleware(s *store.Store, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v := r.Header.Get("x-loader")
		if v == "" {
			next.ServeHTTP(w, r)
			return
		}
		wait := 16 * time.Millisecond // dataloadgen の既定
		if d, err := time.ParseDuration(v); err == nil {
			wait = d
		}
		ctx := context.WithValue(r.Context(), loadersKey{}, newLoaders(s, wait))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
