package main

// 画面の形にせず、部品ごとに返す API（ステップ4）。BFF が組み立てる形と、Go が JOIN でまとめて返す形（/timeline）を比べる

import (
	"context"

	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"sns-api/oapi"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ---- DB ----

// timelineEntries は、/timeline と同じ絞り込みで、投稿の列だけを返す
func (s *store) timelineEntries(ctx context.Context, viewer uuid.UUID, limit int, before *uuid.UUID) ([]oapi.Entry, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT p.id, p.author_id, p.body, p.created_at FROM posts p
		WHERE (p.author_id = $1 OR p.author_id IN (
		  SELECT followee_id FROM follows WHERE follower_id = $1 AND status = 'accepted'))
		  AND ($2::uuid IS NULL OR p.id < $2)
		ORDER BY p.id DESC LIMIT $3`, viewer, before, limit+1)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (oapi.Entry, error) {
		var e oapi.Entry
		err := r.Scan(&e.Id, &e.AuthorId, &e.Body, &e.CreatedAt)
		e.CreatedAt = e.CreatedAt.UTC()
		return e, err
	})
}

func (s *store) userParts(ctx context.Context, ids []uuid.UUID) ([]oapi.UserPart, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, name, display_name FROM users WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (oapi.UserPart, error) {
		var u oapi.UserPart
		return u, r.Scan(&u.Id, &u.Name, &u.DisplayName)
	})
}

// likeParts は、見ている人に見える投稿だけ、いいねの数と自分がいいねしたかを返す
func (s *store) likeParts(ctx context.Context, viewer *uuid.UUID, ids []uuid.UUID) ([]oapi.LikePart, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT p.id,
		  (SELECT count(*) FROM likes l WHERE l.post_id = p.id),
		  COALESCE(EXISTS (SELECT 1 FROM likes l WHERE l.post_id = p.id AND l.user_id = $1), false)
		FROM posts p JOIN users u ON u.id = p.author_id
		WHERE p.id = ANY($2) AND `+canSeeSQL, viewer, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (oapi.LikePart, error) {
		var l oapi.LikePart
		return l, r.Scan(&l.PostId, &l.LikeCount, &l.LikedByMe)
	})
}

// ---- ハンドラー ----

func (s *server) GetTimelineEntries(ctx context.Context, req oapi.GetTimelineEntriesRequestObject) (oapi.GetTimelineEntriesResponseObject, error) {
	p, err := mustPrincipal(ctx)
	if err != nil {
		return oapi.GetTimelineEntries401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	limit, before, err := page(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return oapi.GetTimelineEntries400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: badRequest("cursor", err.Error())}, nil
	}
	items, err := s.store.timelineEntries(ctx, p.id, limit, before)
	if err != nil {
		return nil, err
	}
	var next *string
	if len(items) > limit {
		items = items[:limit]
		c := items[limit-1].Id.String()
		next = &c
	}
	return oapi.GetTimelineEntries200JSONResponse{Items: items, NextCursor: next}, nil
}

func (s *server) GetUserPart(ctx context.Context, req oapi.GetUserPartRequestObject) (oapi.GetUserPartResponseObject, error) {
	us, err := s.store.userParts(ctx, []uuid.UUID{req.UserId})
	if err != nil {
		return nil, err
	}
	if len(us) == 0 {
		return oapi.GetUserPart404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("その利用者はいません")}, nil
	}
	return oapi.GetUserPart200JSONResponse(us[0]), nil
}

func (s *server) ListUserParts(ctx context.Context, req oapi.ListUserPartsRequestObject) (oapi.ListUserPartsResponseObject, error) {
	us, err := s.store.userParts(ctx, req.Params.Ids)
	if err != nil {
		return nil, err
	}
	return oapi.ListUserParts200JSONResponse(us), nil
}

func (s *server) GetLikePart(ctx context.Context, req oapi.GetLikePartRequestObject) (oapi.GetLikePartResponseObject, error) {
	ls, err := s.store.likeParts(ctx, viewerID(ctx), []uuid.UUID{req.PostId})
	if err != nil {
		return nil, err
	}
	if len(ls) == 0 {
		return oapi.GetLikePart404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("投稿が見つかりません")}, nil
	}
	return oapi.GetLikePart200JSONResponse(ls[0]), nil
}

func (s *server) ListLikeParts(ctx context.Context, req oapi.ListLikePartsRequestObject) (oapi.ListLikePartsResponseObject, error) {
	ls, err := s.store.likeParts(ctx, viewerID(ctx), req.Params.Ids)
	if err != nil {
		return nil, err
	}
	return oapi.ListLikeParts200JSONResponse(ls), nil
}

// ---- 実験用: わざと遅くする・失敗させる ----

// labFaults は、Go と BFF の間が遠い・Go の一部が遅い・落ちた、を手元で再現する（ステップ4）。
// LAB_DELAY=20ms … 全部のリクエストを待たせる（往復の遅れの代わり）
// LAB_SLOW_PATH=/users/alice/posts LAB_SLOW=2s … そのパスで始まるものだけ、さらに待たせる
// LAB_FAIL_PATH=/parts/likes … そのパスで始まるものを 503 にする
// LAB_LOG=1 … 届いたリクエストを1行ずつログに出す（BFF が Go を何回呼んだかを数える。ステップ5）
func labFaults(next http.Handler) http.Handler {
	delay := durationEnv("LAB_DELAY", 0)
	slowPath, slow := os.Getenv("LAB_SLOW_PATH"), durationEnv("LAB_SLOW", 0)
	failPath := os.Getenv("LAB_FAIL_PATH")
	logAll := os.Getenv("LAB_LOG") == "1"
	if delay == 0 && slowPath == "" && failPath == "" && !logAll {
		return next
	}
	slog.Warn("実験用の遅れ・失敗・ログが有効です", "delay", delay, "slowPath", slowPath, "slow", slow, "failPath", failPath, "log", logAll)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if logAll {
			slog.Info("req", "method", r.Method, "path", r.URL.Path, "auth", r.Header.Get("Authorization") != "")
		}
		d := delay
		if slowPath != "" && strings.HasPrefix(r.URL.Path, slowPath) {
			d += slow
		}
		if d > 0 {
			select {
			case <-time.After(d):
			case <-r.Context().Done():
				return
			}
		}
		if failPath != "" && strings.HasPrefix(r.URL.Path, failPath) {
			writeProblem(w, http.StatusServiceUnavailable, "", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}
