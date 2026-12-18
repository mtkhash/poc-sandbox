package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"sns-api/oapi"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	middleware "github.com/oapi-codegen/nethttp-middleware"
)

// writeProblem はRFC 9457 Problem Details（application/problem+json）を書く。
// 仕様にある400・404は、strictハンドラーが生成された型で返す。ここは、それ以外の経路
// （検証のミドルウェア・本文が読めない・ハンドラーのエラー）から同じ形を返すためのもの。
func writeProblem(w http.ResponseWriter, status int, detail string, fieldErrors []oapi.FieldError) {
	p := oapi.Problem{
		Type:   "about:blank",
		Title:  http.StatusText(status),
		Status: status,
	}
	if detail != "" {
		p.Detail = &detail
	}
	if len(fieldErrors) > 0 {
		p.Errors = &fieldErrors
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(p)
}

// validationErrorHandler は、仕様に合わないリクエストを、フィールドごとの理由を付けた400にする。
// 仕様にないパスは404、パスはあるがメソッドがないものは405（ミドルウェアの既定はどちらも404）。
func validationErrorHandler(_ context.Context, err error, w http.ResponseWriter, r *http.Request, opts middleware.ErrorHandlerOpts) {
	var secErr *openapi3filter.SecurityRequirementsError
	switch {
	case errors.As(err, new(*http.MaxBytesError)):
		// 本文が上限を超えた（Content-Length がなく、読みながら止めた時。day27 ステップ3）。
		// kin-openapi は security を確かめる時に本文を先に全部読む（AuthenticationFunc が本文を読む場合のため）ので、
		// 読めなかった失敗は SecurityRequirementsError の中に入って届く。印の分岐より先に見る
		writeProblem(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("本文は %d バイトまでです", maxBody), nil)
	case errors.As(err, &secErr):
		// 仕様の security を満たさない。理由は方式ごとに並ぶので、1つだけを返す
		if _, ok := principalFrom(r.Context()); ok {
			// 誰かは分かったが、その印ではできない操作（API キーの範囲が足りない・API キーでは使えない）。
			// 401 だと「印を付け直せば通る」と読めるので 403（RFC 6750 の insufficient_scope。day27 ステップ1）
			detail := secErr.Errors[0].Error()
			var se *scopeError
			for _, e := range secErr.Errors {
				if errors.As(e, &se) {
					detail = se.Error()
					w.Header().Set("WWW-Authenticate", `Bearer realm="sns", error="insufficient_scope", scope="`+strings.Join(se.need, " ")+`"`)
					break
				}
			}
			writeProblem(w, http.StatusForbidden, detail, nil)
			return
		}
		w.Header().Set("WWW-Authenticate", `Bearer realm="sns"`)
		writeProblem(w, http.StatusUnauthorized, "ログインしていません", nil)
	case errors.Is(err, routers.ErrMethodNotAllowed):
		writeProblem(w, http.StatusMethodNotAllowed, "このパスでは使えないメソッドです", nil)
	case errors.Is(err, routers.ErrPathNotFound):
		writeProblem(w, http.StatusNotFound, "このパスはありません", nil)
	default:
		status := opts.StatusCode
		if status == 0 {
			status = http.StatusBadRequest
		}
		writeProblem(w, status, "リクエストが仕様に合いません", fieldErrors(err))
	}
}

// OpenAPI 3.1 のパラメーターの検証は JSON Schema のライブラリが行い、理由の先頭に
// 「jsonschema validation failed with（スキーマのURL）」と「at（場所）」の内部の文言が付くので取り除く
var jsonschemaPrefix = regexp.MustCompile(`^jsonschema validation failed with '[^']*'\n- at '[^']*': `)

// fieldErrors は、kin-openapi の検証のエラーを、どのフィールドの何が悪いかの一覧にする。
func fieldErrors(err error) []oapi.FieldError {
	var out []oapi.FieldError
	var walk func(field string, err error)
	walk = func(field string, err error) {
		// errors.As だと、RequestError の中の MultiError を先に見つけてパラメーターの名前を落とすので、
		// 外側から1段ずつ型で見る
		switch e := err.(type) {
		case openapi3.MultiError:
			for _, inner := range e {
				walk(field, inner)
			}
		case *openapi3filter.RequestError:
			if e.Parameter != nil {
				field = e.Parameter.Name
			}
			if e.Err != nil {
				walk(field, e.Err)
			} else {
				out = append(out, oapi.FieldError{Field: field, Code: oapi.Invalid, Message: e.Reason})
			}
		case *openapi3.SchemaError:
			// 本文の中の場所（例: ["title"]）。パラメーターの時は空なので、パラメーターの名前を使う
			if ptr := e.JSONPointer(); len(ptr) > 0 {
				field = strings.Join(ptr, ".")
			}
			fe := oapi.FieldError{Field: field, Code: schemaCode(e.SchemaField), Message: jsonschemaPrefix.ReplaceAllString(e.Reason, "")}
			if e.Schema != nil {
				switch fe.Code {
				case oapi.MinLength:
					n := int(e.Schema.MinLength)
					fe.Limit = &n
				case oapi.MaxLength:
					if e.Schema.MaxLength != nil {
						n := int(*e.Schema.MaxLength)
						fe.Limit = &n
					}
				}
			}
			out = append(out, fe)
		default:
			out = append(out, oapi.FieldError{Field: field, Code: oapi.Invalid, Message: err.Error()})
		}
	}
	walk("", err)
	return out
}

// schemaCode は、kin-openapi がどの決まり（スキーマのキーワード）で落としたかを、仕様の FieldError.code にする。
// 利用者に見せる文は BFF が code から作る（Go は画面の言葉を持たない。ステップ6）
func schemaCode(keyword string) oapi.FieldErrorCode {
	switch keyword {
	case "required":
		return oapi.Required
	case "minLength":
		return oapi.MinLength
	case "maxLength":
		return oapi.MaxLength
	case "pattern":
		return oapi.Pattern
	case "format":
		return oapi.Format
	case "type":
		return oapi.Type
	case "additionalProperties":
		return oapi.UnknownField
	default:
		return oapi.Invalid
	}
}
