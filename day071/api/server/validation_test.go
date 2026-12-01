package server

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/mtkhash/poc-sandbox/day071/api/gen/board/v1/boardv1connect"
)

// day14 の7つの決まり（a〜g）を、Connect の JSON で送る（day71 ステップ1）。
// 素の proto3（検証なし）と、protovalidate のインターセプターありで比べる。
func TestSchemaOnlyValidation(t *testing.T) {
	const id = "019a1b2c-3d4e-7f00-8a1b-2c3d4e5f6a7b"
	cases := []struct{ name, method, body string }{
		{"a 必須（authorName なし）", "CreatePost", `{"title":"x","body":"y"}`},
		{"b 知らない欄", "CreatePost", `{"title":"x","body":"y","authorName":"z","admin":true}`},
		{"c 文字数 101字", "CreatePost", `{"title":"` + strings.Repeat("あ", 101) + `","body":"y","authorName":"z"}`},
		{"c' 文字数 空文字", "CreatePost", `{"title":"","body":"y","authorName":"z"}`},
		{"d 空白だけ", "CreatePost", `{"title":"   ","body":"y","authorName":"z"}`},
		{"e UUID の形", "GetPost", `{"id":"not-a-uuid"}`},
		{"e' UUID v7", "GetPost", `{"id":"` + id + `"}`},
		{"f PATCH は1つ以上", "UpdatePost", `{"id":"` + id + `"}`},
		{"g PATCH の title: null", "UpdatePost", `{"id":"` + id + `","body":"y","title":null}`},
		{"x 型違い（title に数）", "CreatePost", `{"title":1,"body":"y","authorName":"z"}`},
	}
	for _, mode := range []string{"素の proto3", "protovalidate"} {
		stub := &Stub{}
		var srv *connect.Server
		if mode == "protovalidate" {
			srv = connect.NewServer(ValidateInterceptor())
		} else {
			srv = connect.NewServer()
		}
		boardv1connect.RegisterBoardServiceHandler(srv, stub)
		mux := http.NewServeMux()
		connecthttp.Mount(mux, srv)
		ts := httptest.NewServer(mux)
		for _, c := range cases {
			stub.Last = nil
			res, err := http.Post(ts.URL+"/board.v1.BoardService/"+c.method, "application/json", strings.NewReader(c.body))
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(res.Body)
			res.Body.Close()
			got := "（ハンドラーまで届かず）"
			if stub.Last != nil {
				got = protojson.Format(stub.Last)
			}
			fmt.Printf("[%s] %s → %d %s\n    届いた値: %s\n", mode, c.name, res.StatusCode, truncate(string(b)), strings.Join(strings.Fields(got), " "))
		}
		ts.Close()
	}
}

func truncate(s string) string {
	if len([]rune(s)) > 160 {
		return string([]rune(s)[:160]) + "…"
	}
	return s
}
