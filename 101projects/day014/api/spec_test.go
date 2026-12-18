package main

import (
	"encoding/json"
	"strings"
	"testing"

	"board-api/oapi"

	"github.com/getkin/kin-openapi/openapi3"
)

// 生成したコードに埋め込んだ仕様が、openapi.yaml と同じか。検証のミドルウェアは埋め込んだ方を使うので、
// openapi.yaml を直して go generate ./... を忘れると、仕様と違う検証が動く（ステップ7で一度起きた）。
func TestEmbeddedSpecIsUpToDate(t *testing.T) {
	want, err := openapi3.NewLoader().LoadFromFile("../openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	got, err := oapi.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	// oapi-codegen は、埋め込む仕様の operationId を Go の名前に合わせて大文字始まりにする（listPosts → ListPosts）ので、
	// 比べる前にそろえる
	for _, spec := range []*openapi3.T{want, got} {
		for _, item := range spec.Paths.Map() {
			for _, op := range item.Operations() {
				op.OperationID = strings.ToLower(op.OperationID[:1]) + op.OperationID[1:]
			}
		}
	}
	w, _ := json.Marshal(want)
	g, _ := json.Marshal(got)
	if string(w) != string(g) {
		t.Error("oapi/oapi.gen.go の仕様が openapi.yaml と違う。go generate ./... で作り直す")
	}
}
