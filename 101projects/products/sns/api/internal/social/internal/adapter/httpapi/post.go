package httpapi

import (
	"context"
	"errors"
	"sns-api/internal/shared/httpenv"

	"sns-api/internal/social/internal/core/post"
	"sns-api/oapi"

	"github.com/google/uuid"
)

const defaultLimit = 20 // 仕様の Limit の default。生成したコードも検証のミドルウェアも、既定値を入れてくれない（day23 と同じ）

// page は、件数と「この id より古いもの」を読む。カーソルは前のページの最後の投稿の id（UUIDv7 なので id の順 = 時刻の順）
func page(limit *int, cursor *string) (int, *uuid.UUID, error) {
	n := defaultLimit
	if limit != nil {
		n = *limit
	}
	if cursor == nil {
		return n, nil, nil
	}
	id, err := uuid.Parse(*cursor)
	if err != nil {
		return 0, nil, errors.New("前のページの nextCursor をそのまま渡してください")
	}
	return n, &id, nil
}

func nextCursor(id *uuid.UUID) *string {
	if id == nil {
		return nil
	}
	c := id.String()
	return &c
}

// PostAPI は、投稿・いいね・タイムライン・部品としての投稿の操作
type PostAPI struct {
	Core  *post.Service
	Env   httpenv.Env
	Media MediaURLs // 画像を読む URL を作る（day55 ステップ6）。ストレージを使わない設定では nil
}

// MediaURLs は、*media.Service が満たす。投稿を読む SQL が「見てよい」と決めた投稿の画像にだけ、署名した URL を付ける
type MediaURLs interface {
	URLs(ctx context.Context, owner, id uuid.UUID, contentType string) (display, thumb string, err error)
}

func (h *PostAPI) toPost(ctx context.Context, p post.Post) (oapi.Post, error) {
	media := make([]oapi.PostMedia, 0, len(p.Media))
	for _, m := range p.Media {
		if h.Media == nil {
			break
		}
		display, thumb, err := h.Media.URLs(ctx, m.Owner, m.ID, m.ContentType)
		if err != nil {
			return oapi.Post{}, err
		}
		media = append(media, oapi.PostMedia{Id: m.ID, ContentType: oapi.PostMediaContentType(m.ContentType), Width: m.Width, Height: m.Height, Url: display, ThumbUrl: thumb})
	}
	return oapi.Post{Id: p.ID, Body: p.Body, CreatedAt: p.CreatedAt, Media: media,
		Author: oapi.UserSummary{Name: p.Author.Name, DisplayName: p.Author.DisplayName},
		Likes:  oapi.PostLikes{Count: p.Likes.Count, ByMe: p.Likes.ByMe}}, nil
}

func (h *PostAPI) toPosts(ctx context.Context, page post.Page[post.Post]) ([]oapi.Post, error) {
	out := make([]oapi.Post, 0, len(page.Items))
	for _, p := range page.Items {
		op, err := h.toPost(ctx, p)
		if err != nil {
			return nil, err
		}
		out = append(out, op)
	}
	return out, nil
}

func (h *PostAPI) CreatePost(ctx context.Context, req oapi.CreatePostRequestObject) (oapi.CreatePostResponseObject, error) {
	me, err := h.Env.Caller(ctx)
	if err != nil {
		return oapi.CreatePost401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	var media []uuid.UUID
	if req.Body.MediaIds != nil {
		media = *req.Body.MediaIds
	}
	key := ""
	if req.Params.IdempotencyKey != nil {
		key = *req.Params.IdempotencyKey
	}
	p, err := h.Core.CreateOnce(ctx, me, key, req.Body.Body, media...)
	var blocked *post.BlockedError
	switch {
	case errors.Is(err, post.ErrKeyReused):
		return oapi.CreatePost422ApplicationProblemPlusJSONResponse(problem(422, "Unprocessable Content", "同じ Idempotency-Key で、本文か画像が1回目と違います")), nil
	case errors.As(err, &blocked):
		return oapi.CreatePost422ApplicationProblemPlusJSONResponse(problem(422, "Unprocessable Content", blocked.Reason)), nil
	case errors.Is(err, post.ErrMediaUnusable):
		return oapi.CreatePost400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: badRequest("mediaIds", "使えない画像があります（complete まで済んだ自分の画像だけ添えられます）")}, nil
	case errors.Is(err, post.ErrMediaInUse):
		return oapi.CreatePost409ApplicationProblemPlusJSONResponse(problem(409, "Conflict", "画像がもうほかの投稿に付いています")), nil
	}
	if err != nil {
		return nil, err
	}
	op, err := h.toPost(ctx, p)
	if err != nil {
		return nil, err
	}
	return oapi.CreatePost201JSONResponse(op), nil
}

func (h *PostAPI) GetPost(ctx context.Context, req oapi.GetPostRequestObject) (oapi.GetPostResponseObject, error) {
	p, err := h.Core.Get(ctx, h.Env.Viewer(ctx), req.PostId)
	if errors.Is(err, post.ErrNotFound) {
		// 鍵アカウントの投稿は id だけでは「ある」ことも教えない（一覧と違い、id は推測・転送で手に入りうる）
		return oapi.GetPost404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("投稿が見つかりません")}, nil
	}
	if err != nil {
		return nil, err
	}
	op, err := h.toPost(ctx, p)
	if err != nil {
		return nil, err
	}
	return oapi.GetPost200JSONResponse(op), nil
}

func (h *PostAPI) DeletePost(ctx context.Context, req oapi.DeletePostRequestObject) (oapi.DeletePostResponseObject, error) {
	me, err := h.Env.Caller(ctx)
	if err != nil {
		return oapi.DeletePost401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	err = h.Core.Delete(ctx, me, req.PostId)
	switch {
	case errors.Is(err, post.ErrNotFound):
		return oapi.DeletePost404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("投稿が見つかりません")}, nil
	case errors.Is(err, post.ErrForbidden):
		return oapi.DeletePost403ApplicationProblemPlusJSONResponse{ForbiddenApplicationProblemPlusJSONResponse: forbidden("自分の投稿だけ消せます")}, nil
	case err != nil:
		return nil, err
	}
	return oapi.DeletePost204Response{}, nil
}

func (h *PostAPI) LikePost(ctx context.Context, req oapi.LikePostRequestObject) (oapi.LikePostResponseObject, error) {
	me, err := h.Env.Caller(ctx)
	if err != nil {
		return oapi.LikePost401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	err = h.Core.Like(ctx, me, req.PostId, true)
	if errors.Is(err, post.ErrNotFound) {
		return oapi.LikePost404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("投稿が見つかりません")}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.LikePost204Response{}, nil
}

func (h *PostAPI) UnlikePost(ctx context.Context, req oapi.UnlikePostRequestObject) (oapi.UnlikePostResponseObject, error) {
	me, err := h.Env.Caller(ctx)
	if err != nil {
		return oapi.UnlikePost401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	err = h.Core.Like(ctx, me, req.PostId, false)
	if errors.Is(err, post.ErrNotFound) {
		return oapi.UnlikePost404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("投稿が見つかりません")}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.UnlikePost204Response{}, nil
}

func (h *PostAPI) GetTimeline(ctx context.Context, req oapi.GetTimelineRequestObject) (oapi.GetTimelineResponseObject, error) {
	me, err := h.Env.Caller(ctx)
	if err != nil {
		return oapi.GetTimeline401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	limit, before, err := page(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return oapi.GetTimeline400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: badRequest("cursor", err.Error())}, nil
	}
	pg, err := h.Core.Timeline(ctx, me, limit, before)
	if err != nil {
		return nil, err
	}
	items, err := h.toPosts(ctx, pg)
	if err != nil {
		return nil, err
	}
	return oapi.GetTimeline200JSONResponse{Items: items, NextCursor: nextCursor(pg.Next)}, nil
}

func (h *PostAPI) ListUserPosts(ctx context.Context, req oapi.ListUserPostsRequestObject) (oapi.ListUserPostsResponseObject, error) {
	limit, before, err := page(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return oapi.ListUserPosts400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: badRequest("cursor", err.Error())}, nil
	}
	pg, err := h.Core.UserPosts(ctx, h.Env.Viewer(ctx), req.Name, limit, before)
	switch {
	case errors.Is(err, post.ErrNotFound):
		return oapi.ListUserPosts404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("その利用者はいません")}, nil
	case errors.Is(err, post.ErrPrivate):
		return oapi.ListUserPosts403ApplicationProblemPlusJSONResponse{ForbiddenApplicationProblemPlusJSONResponse: forbidden("鍵アカウントです。フォローが承認されると見られます")}, nil
	case err != nil:
		return nil, err
	}
	items, err := h.toPosts(ctx, pg)
	if err != nil {
		return nil, err
	}
	return oapi.ListUserPosts200JSONResponse{Items: items, NextCursor: nextCursor(pg.Next)}, nil
}

func (h *PostAPI) GetTimelineEntries(ctx context.Context, req oapi.GetTimelineEntriesRequestObject) (oapi.GetTimelineEntriesResponseObject, error) {
	me, err := h.Env.Caller(ctx)
	if err != nil {
		return oapi.GetTimelineEntries401ApplicationProblemPlusJSONResponse{UnauthorizedApplicationProblemPlusJSONResponse: unauthorized(err.Error())}, nil
	}
	limit, before, err := page(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return oapi.GetTimelineEntries400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: badRequest("cursor", err.Error())}, nil
	}
	pg, err := h.Core.Entries(ctx, me, limit, before)
	if err != nil {
		return nil, err
	}
	items := make([]oapi.Entry, 0, len(pg.Items))
	for _, e := range pg.Items {
		items = append(items, oapi.Entry{Id: e.ID, AuthorId: e.AuthorID, Body: e.Body, CreatedAt: e.CreatedAt})
	}
	return oapi.GetTimelineEntries200JSONResponse{Items: items, NextCursor: nextCursor(pg.Next)}, nil
}

func likePart(l post.LikePart) oapi.LikePart {
	return oapi.LikePart{PostId: l.PostID, LikeCount: l.Count, LikedByMe: l.ByMe}
}

func (h *PostAPI) GetLikePart(ctx context.Context, req oapi.GetLikePartRequestObject) (oapi.GetLikePartResponseObject, error) {
	parts, err := h.Core.LikeParts(ctx, h.Env.Viewer(ctx), []uuid.UUID{req.PostId})
	if err != nil {
		return nil, err
	}
	if len(parts) == 0 {
		return oapi.GetLikePart404ApplicationProblemPlusJSONResponse{NotFoundApplicationProblemPlusJSONResponse: notFound("投稿が見つかりません")}, nil
	}
	return oapi.GetLikePart200JSONResponse(likePart(parts[0])), nil
}

func (h *PostAPI) ListLikeParts(ctx context.Context, req oapi.ListLikePartsRequestObject) (oapi.ListLikePartsResponseObject, error) {
	parts, err := h.Core.LikeParts(ctx, h.Env.Viewer(ctx), req.Params.Ids)
	if err != nil {
		return nil, err
	}
	out := make([]oapi.LikePart, 0, len(parts))
	for _, l := range parts {
		out = append(out, likePart(l))
	}
	return oapi.ListLikeParts200JSONResponse(out), nil
}
