package main

import (
	"context"
	"errors"

	"sns-api/internal/adapter/httpapi"
	"sns-api/oapi"
)

// server は生成した StrictServerInterface を満たす。返せるのは、仕様に書いた状態コードの型だけ。
type server struct {
	store *store
	cfg   authConfig
	rs    *redisBuckets // 回数のバケツの置き場所（day34 ステップ3）。nil ならメモリ
	fail  failMode
	// core に移した機能（day35）。埋め込んだ型のメソッドが、StrictServerInterface の該当の操作を満たす
	*httpapi.ResetAPI    // パスワードのリセット（day31 ステップ4）
	*httpapi.VerifyAPI   // メールの確認と変更（day32）
	*httpapi.FollowAPI   // フォローと承認
	*httpapi.UserAPI     // 自分・プロフィール・部品としての利用者
	*httpapi.PostAPI     // 投稿・いいね・タイムライン・部品としての投稿
	*httpapi.AIAPI       // 判定・要約
	*httpapi.AccountAPI  // 登録・ログイン・リフレッシュトークン
	*httpapi.IdentityAPI // Google でのログインとひも付け
	*httpapi.APIKeyAPI   // API キー
}

var _ oapi.StrictServerInterface = (*server)(nil)

func problem(status int, title, detail string) oapi.Problem {
	return oapi.Problem{Type: "about:blank", Title: title, Status: status, Detail: &detail}
}

func notFound(detail string) oapi.NotFoundApplicationProblemPlusJSONResponse {
	return oapi.NotFoundApplicationProblemPlusJSONResponse(problem(404, "Not Found", detail))
}

func unauthorized(detail string) oapi.UnauthorizedApplicationProblemPlusJSONResponse {
	return oapi.UnauthorizedApplicationProblemPlusJSONResponse(problem(401, "Unauthorized", detail))
}

func forbidden(detail string) oapi.ForbiddenApplicationProblemPlusJSONResponse {
	return oapi.ForbiddenApplicationProblemPlusJSONResponse(problem(403, "Forbidden", detail))
}

func badRequest(field, message string) oapi.BadRequestApplicationProblemPlusJSONResponse {
	detail := "リクエストが仕様に合いません"
	errs := []oapi.FieldError{{Field: field, Code: oapi.Invalid, Message: message}}
	return oapi.BadRequestApplicationProblemPlusJSONResponse{Type: "about:blank", Title: "Bad Request", Status: 400, Detail: &detail, Errors: &errs}
}

// mustPrincipal は、security のある操作なのに「誰か」が付いていない時（仕様の security の書き忘れなど）に止める（day23 と同じ）
var errNoPrincipal = errors.New("ログインしていません")

func mustPrincipal(ctx context.Context) (principal, error) {
	p, ok := principalFrom(ctx)
	if !ok {
		return principal{}, errNoPrincipal
	}
	return p, nil
}

// ---- 登録・ログイン ----

// ---- 自分 ----

// ---- プロフィールとフォロー ----

// ---- 投稿 ----

// ---- AI（day28） ----

// ---- ページング ----
