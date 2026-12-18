package main

// 外向けの版（day27 ステップ4）。ハンドラーは最新（v2）の形だけを返し、古い版の入口で、
// 「版の変更」ごとに新しい形から古い形へ戻す（Stripe の版の変換と同じ考え方）。版を増やしても、ハンドラーと SQL は1つのまま

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"
)

// change は、ある版で入れた互換を壊す変更1つ。down は、新しい形の JSON（map・slice）を、その前の版の形に直す
type change struct {
	name string
	down func(v any)
	// downStatus は、古い版にない状態コードを、古い版にある形に直す（本文も合わせて直す。day28）
	downStatus func(status int, v any) int
}

// v2Changes は、v1 → v2 で入れた変更。v1 で返す時は、これを全部（新しい順に）当てる。
// limit の上限（100 → 50）は応答ではなくリクエストの決まりなので、ここにはない。/v1 は凍結した v1.yaml で検証するので 100 まで通り、
// ハンドラーは 100 件でも返せる（古い版を残すと、絞りたい決まりも古い版のために残る）
var v2Changes = []change{
	{name: "投稿のいいねを likes にまとめた", down: walkPosts(func(p map[string]any) {
		likes, ok := p["likes"].(map[string]any)
		if !ok {
			return
		}
		p["likeCount"], p["likedByMe"] = likes["count"], likes["byMe"]
		delete(p, "likes")
	})},
	// day28 で投稿の前に荒らしの判定を入れ、載せない時は 422 にした。凍結した v1.yaml に 422 はないので（そのままだと
	// 応答の確かめで 500）、v1 では v1 にもある「400・body が不正」に直し、理由は message に入れる
	{name: "荒らしと判定した投稿を 422 で断る", downStatus: func(status int, v any) int {
		p, ok := v.(map[string]any)
		if status != http.StatusUnprocessableEntity || !ok {
			return status
		}
		p["status"], p["title"] = http.StatusBadRequest, http.StatusText(http.StatusBadRequest)
		p["errors"] = []any{map[string]any{"field": "body", "code": "invalid", "message": p["detail"]}}
		return http.StatusBadRequest
	}},
	// day55 ステップ5 で投稿に画像を添えた。v2 には足すだけ（互換を壊さない）。凍結した v1 の投稿には media がないので消す
	{name: "投稿に画像（media）を添えた", down: walkPosts(func(p map[string]any) { delete(p, "media") })},
}

// walkPosts は、JSON の中の投稿（author と likes を持つもの）を全部たどる（1つ・一覧の items のどちらでも）
func walkPosts(fn func(map[string]any)) func(any) {
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if _, ok := x["author"]; ok {
				if _, ok := x["likes"]; ok {
					fn(x)
				}
			}
			for _, c := range x {
				walk(c)
			}
		case []any:
			for _, c := range x {
				walk(c)
			}
		}
	}
	return walk
}

// sunset は、古い版の終わりの知らせ。Deprecation（RFC 9745、いつから非推奨か）・Sunset（RFC 8594、いつ止めるか）・
// Link（後継の版と、案内のページ）を、その版の全部の応答に付ける
type sunset struct {
	deprecated, sunset time.Time
	successor, docs    string
}

func (s *sunset) set(h http.Header) {
	h.Set("Deprecation", "@"+strconv.FormatInt(s.deprecated.Unix(), 10))
	h.Set("Sunset", s.sunset.UTC().Format(http.TimeFormat))
	h.Add("Link", `<`+s.successor+`>; rel="successor-version"`)
	h.Add("Link", `<`+s.docs+`>; rel="deprecation"`)
}

// version は、外向けの1つの版の入口の内側（検証とハンドラーの間）に置く。
//   - changes があれば、ハンドラーの応答を古い形に戻す
//   - checkResponses なら、返す応答をその版の仕様で確かめ、合わなければ 500 にする（手元・CI で約束を破っていないかを見る用。本番では切る）
//   - end があれば、終わりの知らせを付ける
func version(spec *openapi3.T, changes []change, end *sunset, checkResponses bool, next http.Handler) (http.Handler, error) {
	router, err := gorillamux.NewRouter(spec)
	if err != nil {
		return nil, err
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if end != nil {
			end.set(w.Header())
			// 止めた後は 410 Gone（「もうない」。404 だとパスの書き間違いと区別できない）
			if !time.Now().Before(end.sunset) {
				writeProblem(w, http.StatusGone, "この版は "+end.sunset.Format(time.DateOnly)+" に止めました。"+end.successor+" に移ってください（"+end.docs+"）", nil)
				return
			}
		}
		if len(changes) == 0 && !checkResponses {
			next.ServeHTTP(w, r)
			return
		}
		rec := &recorder{header: w.Header(), status: http.StatusOK}
		next.ServeHTTP(rec, r)
		body := rec.buf.Bytes()
		ct := rec.header.Get("Content-Type")
		isJSON := strings.HasPrefix(ct, "application/json") || strings.HasPrefix(ct, "application/problem+json")
		if len(changes) > 0 && isJSON && len(body) > 0 {
			var v any
			if err := json.Unmarshal(body, &v); err == nil {
				for i := len(changes) - 1; i >= 0; i-- {
					if changes[i].down != nil {
						changes[i].down(v)
					}
					if changes[i].downStatus != nil {
						rec.status = changes[i].downStatus(rec.status, v)
					}
				}
				body, _ = json.Marshal(v)
			}
		}
		if checkResponses {
			if err := checkResponse(router, r, rec.status, rec.header, body); err != nil {
				slog.ErrorContext(r.Context(), "応答が仕様に合いません", "path", r.URL.Path, "status", rec.status, "err", err)
				writeProblem(w, http.StatusInternalServerError, "", nil)
				return
			}
		}
		w.Header().Del("Content-Length")
		w.WriteHeader(rec.status)
		_, _ = w.Write(body)
	}), nil
}

// checkResponse は、応答をその版の仕様（状態コード・ヘッダー・本文の形）で確かめる
func checkResponse(router routers.Router, r *http.Request, status int, h http.Header, body []byte) error {
	route, params, err := router.FindRoute(r)
	if err != nil {
		return err
	}
	return openapi3filter.ValidateResponse(r.Context(), &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{Request: r, PathParams: params, Route: route},
		Status:                 status,
		Header:                 h,
		Body:                   io.NopCloser(bytes.NewReader(body)),
		Options:                &openapi3filter.Options{IncludeResponseStatus: true, MultiError: true},
	})
}

// recorder は、ハンドラーの応答をいったん溜める（ヘッダーは本物と共有し、本文と状態コードだけ溜める）
type recorder struct {
	header http.Header
	status int
	buf    bytes.Buffer
}

func (r *recorder) Header() http.Header         { return r.header }
func (r *recorder) WriteHeader(code int)        { r.status = code }
func (r *recorder) Write(b []byte) (int, error) { return r.buf.Write(b) }
