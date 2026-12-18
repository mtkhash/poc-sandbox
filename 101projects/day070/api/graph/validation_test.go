package graph

// day70 ステップ1: day14 の OpenAPI がコードなしで守っていた入力の決まりを、GraphQL のスキーマだけで守れるか。
// resolver は届いた値をそのまま返す仮のもの。errors が返れば「実行の前に弾かれた」、data が返れば「resolver まで届いた」。

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/transport"
)

func newHandler() http.Handler {
	srv := handler.New(NewExecutableSchema(Config{Resolvers: &Resolver{}}))
	srv.AddTransport(transport.POST{})
	return srv
}

// post は状態コードと本文をそのまま返す（gqlgen の client は 200 以外をエラーにするので使わない）
func post(h http.Handler, query string, vars map[string]any) (int, string) {
	b, _ := json.Marshal(map[string]any{"query": query, "variables": vars})
	req := httptest.NewRequest(http.MethodPost, "/graphql", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, strings.TrimSpace(rec.Body.String())
}

func TestSchemaOnlyValidation(t *testing.T) {
	h := newHandler()
	cases := []struct {
		rule, name, query string
		vars              map[string]any
	}{
		{"a 必須", "authorName なし", `mutation($in: CreatePostInput!){ createPost(input:$in){ id } }`,
			map[string]any{"in": map[string]any{"title": "t", "body": "b"}}},
		{"b 知らない欄", "admin: true を足す", `mutation($in: CreatePostInput!){ createPost(input:$in){ id } }`,
			map[string]any{"in": map[string]any{"title": "t", "body": "b", "authorName": "a", "admin": true}}},
		{"c 文字数", "title 101字", `mutation($in: CreatePostInput!){ createPost(input:$in){ title } }`,
			map[string]any{"in": map[string]any{"title": strings.Repeat("あ", 101), "body": "b", "authorName": "a"}}},
		{"c 文字数", "title 空文字", `mutation($in: CreatePostInput!){ createPost(input:$in){ title } }`,
			map[string]any{"in": map[string]any{"title": "", "body": "b", "authorName": "a"}}},
		{"d 空白だけ", "title が空白3つ", `mutation($in: CreatePostInput!){ createPost(input:$in){ title } }`,
			map[string]any{"in": map[string]any{"title": "   ", "body": "b", "authorName": "a"}}},
		{"e UUID", "id が not-a-uuid", `query{ post(id:"not-a-uuid"){ id } }`, nil},
		{"e UUID", "変数で not-a-uuid", `query($id: UUID!){ post(id:$id){ id } }`, map[string]any{"id": "not-a-uuid"}},
		{"e UUID", "v7", `query{ post(id:"019ad000-0000-7000-8000-000000000001"){ id } }`, nil},
		{"e UUID", "v4", `query{ post(id:"f47ac10b-58cc-4372-a567-0e02b2c3d479"){ id } }`, nil},
		{"e UUID", "波かっこ付き", `query{ post(id:"{019ad000-0000-7000-8000-000000000001}"){ id } }`, nil},
		{"e UUID", "urn:uuid: 付き", `query{ post(id:"urn:uuid:019ad000-0000-7000-8000-000000000001"){ id } }`, nil},
		{"e UUID", "ハイフンなし32桁", `query{ post(id:"019ad000000070008000000000000001"){ id } }`, nil},
		{"(参考) 複数", "authorName なし＋admin", `mutation($in: CreatePostInput!){ createPost(input:$in){ id } }`,
			map[string]any{"in": map[string]any{"title": "t", "body": "b", "admin": true}}},
		{"f PATCH 1つ以上", "input が {}", `mutation{ updatePost(id:"019ad000-0000-7000-8000-000000000001", input:{}){ title body } }`, nil},
		{"g PATCH の null", "title: null を明示", `mutation{ updatePost(id:"019ad000-0000-7000-8000-000000000001", input:{title:null}){ title body } }`, nil},
		{"(参考) 型", "title に数値", `mutation{ createPost(input:{title:1, body:"b", authorName:"a"}){ id } }`, nil},
		{"(参考) 無い欄", "存在しない欄を選ぶ", `{ post(id:"019ad000-0000-7000-8000-000000000001"){ secret } }`, nil},
	}
	for _, tc := range cases {
		code, body := post(h, tc.query, tc.vars)
		verdict := "通った"
		if strings.Contains(body, `"errors"`) {
			verdict = "弾いた"
		}
		t.Logf("%s | %s | %s | %d | %s", tc.rule, tc.name, verdict, code, body)
	}
}
