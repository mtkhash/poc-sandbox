// Package oapi は ../../openapi.yaml から生成したコード。手で書き換えず、仕様を直して go generate ./... で作り直す。
package oapi

import _ "embed"

//go:generate go tool oapi-codegen -config config.yaml ../../openapi.yaml
//go:generate sh -c "cd ../.. && npx -y @redocly/cli@2.64.1 bundle v1 --remove-unused-components >/dev/null"

// V1Spec は、外向け（/v1）の仕様。openapi.yaml の x-public の操作だけを、API キーの方式だけにしたもの（day27 ステップ2）
//
//go:embed v1.yaml
var V1Spec []byte
