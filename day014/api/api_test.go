package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"board-api/oapi"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// testHandler は、テストごとに新しいデータベースを作り、db/migrations を流して、そこにつないだAPIを返す。
// TEST_DATABASE_URL（例: postgres://app:app@127.0.0.1:5433/board。docker compose up -d db）がなければ飛ばす。
func testHandler(t *testing.T) http.Handler {
	t.Helper()
	adminURL := os.Getenv("TEST_DATABASE_URL")
	if adminURL == "" {
		t.Skip("TEST_DATABASE_URL がないので、DBを使うテストは飛ばす")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close(ctx) })

	name := fmt.Sprintf("board_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, _ = admin.Exec(ctx, "DROP DATABASE "+name)
	})

	files, _ := filepath.Glob("../db/migrations/*.sql") // 名前順（Composeの初回起動と同じ順）
	sort.Strings(files)
	for _, f := range files {
		sql, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
	}

	h, err := newHandler(&server{store: &store{pool: pool}})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func do(t *testing.T, h http.Handler, method, path, body string, out any) int {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if out != nil && rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			t.Fatalf("%s %s: %v; body = %s", method, path, err, rec.Body)
		}
	}
	return rec.Code
}

func createPost(t *testing.T, h http.Handler, title string) oapi.Post {
	t.Helper()
	var p oapi.Post
	body := fmt.Sprintf(`{"title":%q,"body":"本文","authorName":"test"}`, title)
	if code := do(t, h, "POST", "/posts", body, &p); code != 201 {
		t.Fatalf("POST /posts = %d", code)
	}
	return p
}

// ページをめくっている途中で新しい投稿が増えても、同じ投稿が2回出ず、抜けもしない（カーソル方式）。
// オフセット方式（?page=2）だと、増えた分だけ後ろにずれて、1ページ目の最後の投稿が2ページ目にも出る。
func TestListPostsPaging(t *testing.T) {
	h := testHandler(t)
	for i := 1; i <= 25; i++ {
		createPost(t, h, fmt.Sprintf("投稿%02d", i))
	}

	var seen []string
	path := "/posts?limit=10"
	for pageNo := 1; ; pageNo++ {
		var list oapi.PostList
		if code := do(t, h, "GET", path, "", &list); code != 200 {
			t.Fatalf("GET %s = %d", path, code)
		}
		for _, p := range list.Items {
			seen = append(seen, p.Title)
		}
		if pageNo == 1 {
			// 1ページ目を読んだ後に、3件増える（新しい順なので、本来は1ページ目より前に入る）
			for i := 1; i <= 3; i++ {
				createPost(t, h, fmt.Sprintf("途中で増えた%d", i))
			}
		}
		if list.NextCursor == nil {
			break
		}
		path = "/posts?limit=10&cursor=" + *list.NextCursor
	}

	var want []string
	for i := 25; i >= 1; i-- {
		want = append(want, fmt.Sprintf("投稿%02d", i))
	}
	if strings.Join(seen, ",") != strings.Join(want, ",") {
		t.Errorf("めくった順 =\n%v\nwant\n%v", seen, want)
	}
}

func TestDeletePostCascadesComments(t *testing.T) {
	h := testHandler(t)
	p := createPost(t, h, "消す投稿")
	var c oapi.Comment
	if code := do(t, h, "POST", "/posts/"+p.Id.String()+"/comments", `{"body":"コメント","authorName":"test"}`, &c); code != 201 {
		t.Fatalf("POST comments = %d", code)
	}
	if code := do(t, h, "DELETE", "/posts/"+p.Id.String(), "", nil); code != 204 {
		t.Fatalf("DELETE post = %d", code)
	}
	// 投稿がないので、コメントの一覧も、コメントの削除も404
	if code := do(t, h, "GET", "/posts/"+p.Id.String()+"/comments", "", nil); code != 404 {
		t.Errorf("GET comments after delete = %d, want 404", code)
	}
	if code := do(t, h, "DELETE", "/posts/"+p.Id.String()+"/comments/"+c.Id.String(), "", nil); code != 404 {
		t.Errorf("DELETE comment after delete = %d, want 404", code)
	}
}

// 別の投稿のコメントIDを、この投稿のURLで消せない
func TestDeleteCommentOfOtherPost(t *testing.T) {
	h := testHandler(t)
	a := createPost(t, h, "投稿A")
	b := createPost(t, h, "投稿B")
	var c oapi.Comment
	do(t, h, "POST", "/posts/"+a.Id.String()+"/comments", `{"body":"Aへのコメント","authorName":"test"}`, &c)
	if code := do(t, h, "DELETE", "/posts/"+b.Id.String()+"/comments/"+c.Id.String(), "", nil); code != 404 {
		t.Errorf("DELETE /posts/B/comments/(Aのコメント) = %d, want 404", code)
	}
}

func TestUpdatePostPartial(t *testing.T) {
	h := testHandler(t)
	p := createPost(t, h, "元のタイトル")
	var got oapi.Post
	if code := do(t, h, "PATCH", "/posts/"+p.Id.String(), `{"title":"新しいタイトル"}`, &got); code != 200 {
		t.Fatalf("PATCH = %d", code)
	}
	if got.Title != "新しいタイトル" || got.Body != p.Body || got.AuthorName != p.AuthorName {
		t.Errorf("送っていないフィールドまで変わった: %+v", got)
	}
	if !got.UpdatedAt.After(p.UpdatedAt) || !got.CreatedAt.Equal(p.CreatedAt) {
		t.Errorf("updatedAt だけが進むはず: before=%+v after=%+v", p, got)
	}
}

// ステップ7: 仕様に commentCount を足しただけでは、コンパイルもほかのテストも通り、0が返っていた
func TestCommentCount(t *testing.T) {
	h := testHandler(t)
	p := createPost(t, h, "コメント数")
	for i := 0; i < 2; i++ {
		do(t, h, "POST", "/posts/"+p.Id.String()+"/comments", `{"body":"コメント","authorName":"test"}`, nil)
	}
	var got oapi.Post
	do(t, h, "GET", "/posts/"+p.Id.String(), "", &got)
	if got.CommentCount != 2 {
		t.Errorf("commentCount = %d, want 2", got.CommentCount)
	}
	var list oapi.PostList
	do(t, h, "GET", "/posts", "", &list)
	if len(list.Items) != 1 || list.Items[0].CommentCount != 2 {
		t.Errorf("一覧の commentCount = %+v, want 2", list.Items)
	}
}
