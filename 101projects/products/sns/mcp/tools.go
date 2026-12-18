package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// 読み取りの道具だけ（day37 ステップ2）。/v2 の operationId と1対1。書き込みの操作は出さない。
type (
	noInput   struct{}
	nameInput struct {
		Name string `json:"name" jsonschema:"利用者の名前（@の後ろ。英数字と _ - だけ、30文字まで）"`
	}
	pageInput struct {
		Limit  int    `json:"limit,omitempty" jsonschema:"1ページの件数（1〜50、既定 20）"`
		Cursor string `json:"cursor,omitempty" jsonschema:"前のページの結果の nextCursor。最初のページでは付けない"`
	}
	userPostsInput struct {
		Name string `json:"name" jsonschema:"利用者の名前（@の後ろ）"`
		pageInput
	}
	postInput struct {
		PostID string `json:"post_id" jsonschema:"投稿のID（UUID）"`
	}
)

func (p pageInput) query() url.Values {
	q := url.Values{}
	if p.Limit > 0 {
		q.Set("limit", strconv.Itoa(p.Limit))
	}
	if p.Cursor != "" {
		q.Set("cursor", p.Cursor)
	}
	return q
}

var readOnly = &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: ptr(false)}

func ptr[T any](v T) *T { return &v }

// register は道具を server に登録する。入力の JSON Schema は上の型から作られる。
func register(s *mcp.Server, api *apiClient, write bool) {
	// call は API を呼び、成功なら応答の JSON をそのまま本文に、失敗なら isError の結果にする。
	// プロトコルのエラーにしない: 失敗の理由をモデルが読んで、直して呼び直せるようにするため。
	call := func(ctx context.Context, method, path string, q url.Values, body any) (*mcp.CallToolResult, any, error) {
		raw, err := api.do(ctx, method, path, q, body)
		if err != nil {
			var ae *apiError
			var xe *exchangeError // 交換を断られた（day68 ステップ3）。モデルに理由を読ませる
			if errors.As(err, &ae) || errors.As(err, &xe) {
				return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}, nil, nil
			}
			return nil, nil, err
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}}, nil, nil
	}
	run := func(ctx context.Context, path string, q url.Values) (*mcp.CallToolResult, any, error) {
		return call(ctx, http.MethodGet, path, q, nil)
	}

	mcp.AddTool(s, &mcp.Tool{
		Name: "get_me", Title: "自分のプロフィール", Annotations: readOnly,
		Description: "自分（API キー・トークンの持ち主）のプロフィールを返す。名前・自己紹介・鍵アカウントか。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ noInput) (*mcp.CallToolResult, any, error) {
		return run(ctx, "/me", nil)
	})
	mcp.AddTool(s, &mcp.Tool{
		Name: "get_profile", Title: "プロフィール", Annotations: readOnly,
		Description: "利用者のプロフィールと、フォロー数・投稿数、自分から見て投稿が見えるか（canSeePosts）・フォローの状態を返す。鍵アカウントでもプロフィールと数は見える。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in nameInput) (*mcp.CallToolResult, any, error) {
		return run(ctx, "/users/"+url.PathEscape(in.Name), nil)
	})
	mcp.AddTool(s, &mcp.Tool{
		Name: "list_user_posts", Title: "その人の投稿", Annotations: readOnly,
		Description: "利用者の投稿を新しい順に返す。鍵アカウントで、フォローを承認されていなければ 403。続きは nextCursor を cursor に渡す（null なら最後）。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in userPostsInput) (*mcp.CallToolResult, any, error) {
		return run(ctx, "/users/"+url.PathEscape(in.Name)+"/posts", in.query())
	})
	mcp.AddTool(s, &mcp.Tool{
		Name: "get_post", Title: "投稿を1つ", Annotations: readOnly,
		Description: "投稿を1つ返す。見えない投稿は 404（あることも教えない）。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in postInput) (*mcp.CallToolResult, any, error) {
		return run(ctx, "/posts/"+url.PathEscape(in.PostID), nil)
	})
	mcp.AddTool(s, &mcp.Tool{
		Name: "get_timeline", Title: "タイムライン", Annotations: readOnly,
		Description: "自分と、フォロー（承認済み）している人の投稿を新しい順に返す。続きは nextCursor を cursor に渡す。",
		// MCP Apps（day68 ステップ5）: 描けるホストは、この画面に結果を渡して描く。描けないホストは無視して本文（JSON）だけ使う
		Meta: mcp.Meta{"ui": map[string]any{"resourceUri": appURI}},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in pageInput) (*mcp.CallToolResult, any, error) {
		return run(ctx, "/timeline", in.query())
	})
	mcp.AddTool(s, &mcp.Tool{
		Name: "list_follow_requests", Title: "承認待ちのフォロー", Annotations: readOnly,
		Description: "自分への、承認待ちのフォローの申請を古い順に返す（鍵アカウントの時）。承認・拒否はこの道具ではできない。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ noInput) (*mcp.CallToolResult, any, error) {
		return run(ctx, "/me/follow-requests", nil)
	})

	registerResources(s, api) // day68 ステップ5
	if !write {
		return
	}
	// 書き込む道具（day37 ステップ6。-write の時だけ出す）。API キーに write の範囲がなければ、道具が見えても API が 403 で断る
	mcp.AddTool(s, &mcp.Tool{
		Name: "create_post", Title: "投稿する",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: ptr(false), OpenWorldHint: ptr(true)},
		Description: "自分の名前で投稿する（280文字まで）。フォロワーに見える。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		Body string `json:"body" jsonschema:"投稿の本文（280文字まで）"`
	}) (*mcp.CallToolResult, any, error) {
		return call(ctx, http.MethodPost, "/posts", nil, map[string]string{"body": in.Body})
	})
	mcp.AddTool(s, &mcp.Tool{
		Name: "approve_follow_request", Title: "フォローを承認する",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: ptr(false), IdempotentHint: true, OpenWorldHint: ptr(false)},
		Description: "自分への承認待ちのフォローを承認する。承認された人は、鍵アカウントの自分の投稿を見られるようになる。",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in nameInput) (*mcp.CallToolResult, any, error) {
		return call(ctx, http.MethodPost, "/me/follow-requests/"+url.PathEscape(in.Name), nil, nil)
	})
}
