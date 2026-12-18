// Package httpapi は、oapi の StrictServerInterface のうち、core に移した機能の分を満たす（day35）。
// リクエストの形を core の呼び出しに、core の結果を仕様に書いた状態コードの型に直すだけ。oapi の型はここで止める
package httpapi

import "sns-api/oapi"

func problem(status int, title, detail string) oapi.Problem {
	return oapi.Problem{Type: "about:blank", Title: title, Status: status, Detail: &detail}
}

func forbidden(detail string) oapi.ForbiddenApplicationProblemPlusJSONResponse {
	return oapi.ForbiddenApplicationProblemPlusJSONResponse(problem(403, "Forbidden", detail))
}

func conflict(detail string) oapi.ConflictApplicationProblemPlusJSONResponse {
	return oapi.ConflictApplicationProblemPlusJSONResponse(problem(409, "Conflict", detail))
}

func badRequest(field, message string) oapi.BadRequestApplicationProblemPlusJSONResponse {
	detail := "リクエストが仕様に合いません"
	errs := []oapi.FieldError{{Field: field, Code: oapi.Invalid, Message: message}}
	return oapi.BadRequestApplicationProblemPlusJSONResponse{Type: "about:blank", Title: "Bad Request", Status: 400, Detail: &detail, Errors: &errs}
}

func unauthorized(detail string) oapi.UnauthorizedApplicationProblemPlusJSONResponse {
	return oapi.UnauthorizedApplicationProblemPlusJSONResponse(problem(401, "Unauthorized", detail))
}

func notFound(detail string) oapi.NotFoundApplicationProblemPlusJSONResponse {
	return oapi.NotFoundApplicationProblemPlusJSONResponse(problem(404, "Not Found", detail))
}
