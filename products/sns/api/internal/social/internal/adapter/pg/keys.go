package pg

import "sns-api/internal/shared/datakey"

// 暗号の列（day60 ステップ3）
const (
	fieldBody        = datakey.FieldBody
	fieldDisplayName = datakey.FieldDisplayName
	fieldBio         = datakey.FieldBio

	// 鍵がない（退会して消した）人の文の置き換え
	goneName = "（退会した利用者）"
	goneBody = "（読めない投稿）"
)
