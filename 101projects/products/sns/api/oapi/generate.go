// Package oapi は ../../openapi.yaml から生成したコード。手で書き換えず、仕様を直して go generate ./... で作り直す。
package oapi

import _ "embed"

//go:generate go tool oapi-codegen -config config.yaml ../../openapi.yaml
//go:generate sh -c "cd ../.. && npx -y @redocly/cli@2.64.1 bundle v2 --remove-unused-components >/dev/null"

// 外向けの仕様（day27 ステップ2・4）。どちらも openapi.yaml の x-public の操作だけを、API キーの方式だけにしたもの
var (
	// V1Spec は凍結した v1。ステップ2で作り、ステップ4の互換を壊す変更の前の形のまま、生成し直さない
	//
	//go:embed v1.yaml
	V1Spec []byte
	// V2Spec は最新。go generate で openapi.yaml から作り直す
	//
	//go:embed v2.yaml
	V2Spec []byte
)
