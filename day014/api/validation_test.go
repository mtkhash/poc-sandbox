package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"board-api/oapi"
)

// 仕様（openapi.yaml）に合わないリクエストが、ハンドラーに届く前に、Problem Details の400・404・405になるか。
// ハンドラーの中身（DB）には関係しないので、必ずエラーを返す failingServer で確かめる。
func TestValidation(t *testing.T) {
	h, err := newHandler(failingServer{})
	if err != nil {
		t.Fatal(err)
	}
	const v7 = "019a1b2c-3d4e-7f00-8a1b-2c3d4e5f6a7b"

	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantFields []string // errors の field（順不同ではなく、返る順）
	}{
		{"必須がない・空・知らないフィールド", "POST", "/posts", `{"title":"","isAdmin":true}`, 400, []string{"", "title", "title", "body", "authorName"}},
		{"空白だけ", "POST", "/posts", `{"title":"   ","body":"b","authorName":"a"}`, 400, []string{"title"}},
		{"101文字（日本語も文字で数える）", "POST", "/posts", `{"title":"` + strings.Repeat("あ", 101) + `","body":"b","authorName":"a"}`, 400, []string{"title"}},
		{"PATCHが空", "PATCH", "/posts/" + v7, `{}`, 400, []string{""}},
		{"postIdがUUIDでない", "GET", "/posts/123", "", 400, []string{"postId"}},
		{"limitが範囲外", "GET", "/posts?limit=0", "", 400, []string{"limit"}},
		{"limitが数でない", "GET", "/posts?limit=abc", "", 400, []string{"limit"}},
		{"仕様にないパス", "GET", "/users", "", 404, nil},
		{"仕様にないメソッド", "PUT", "/posts", "", 405, nil},
		// ここから下は検証を通り、failingServer が返すエラーで500になる（= 検証で弾かれていない）
		{"100文字は通る", "POST", "/posts", `{"title":"` + strings.Repeat("あ", 100) + `","body":"b","authorName":"a"}`, 500, nil},
		{"UUIDv7は通る", "GET", "/posts/" + v7, "", 500, nil},
		{"limitの上限は通る", "GET", "/posts?limit=100", "", 500, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			if tt.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, tt.wantStatus, rec.Body)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
				t.Errorf("Content-Type = %q, want application/problem+json", ct)
			}
			var p oapi.Problem
			if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
				t.Fatalf("Problem Details として読めない: %v; body = %s", err, rec.Body)
			}
			if p.Status != tt.wantStatus {
				t.Errorf("problem.status = %d, want %d", p.Status, tt.wantStatus)
			}
			var got []string
			if p.Errors != nil {
				for _, e := range *p.Errors {
					got = append(got, e.Field)
				}
			}
			if strings.Join(got, ",") != strings.Join(tt.wantFields, ",") {
				t.Errorf("fields = %q, want %q; body = %s", got, tt.wantFields, rec.Body)
			}
		})
	}
}

var errNotImplemented = errors.New("not implemented")

// failingServer は、どの操作もエラー（= 500）を返す。検証を通ったかどうかだけを見るため。
type failingServer struct{}

func (failingServer) ListPosts(context.Context, oapi.ListPostsRequestObject) (oapi.ListPostsResponseObject, error) {
	return nil, errNotImplemented
}

func (failingServer) CreatePost(context.Context, oapi.CreatePostRequestObject) (oapi.CreatePostResponseObject, error) {
	return nil, errNotImplemented
}

func (failingServer) GetPost(context.Context, oapi.GetPostRequestObject) (oapi.GetPostResponseObject, error) {
	return nil, errNotImplemented
}

func (failingServer) UpdatePost(context.Context, oapi.UpdatePostRequestObject) (oapi.UpdatePostResponseObject, error) {
	return nil, errNotImplemented
}

func (failingServer) DeletePost(context.Context, oapi.DeletePostRequestObject) (oapi.DeletePostResponseObject, error) {
	return nil, errNotImplemented
}

func (failingServer) ListComments(context.Context, oapi.ListCommentsRequestObject) (oapi.ListCommentsResponseObject, error) {
	return nil, errNotImplemented
}

func (failingServer) CreateComment(context.Context, oapi.CreateCommentRequestObject) (oapi.CreateCommentResponseObject, error) {
	return nil, errNotImplemented
}

func (failingServer) DeleteComment(context.Context, oapi.DeleteCommentRequestObject) (oapi.DeleteCommentResponseObject, error) {
	return nil, errNotImplemented
}
