// Package notice は、利用者宛ての知らせ（day56）。誰宛てかと何が起きたかだけを持ち、どう届けるか（SSE・WebSocket・Redis）は adapter が決める
package notice

import "github.com/google/uuid"

// Event は、1件の知らせ。Type は SSE の event: に、Data は JSON にして data: に入る
type Event struct {
	ID   int64 // 表の番号（day56 ステップ2）。SSE の id: に入る。表に書けなかった時は 0（id: を付けない）
	Type string
	Data any
}

// Like は、自分の投稿にいいねが付いた知らせ
type Like struct {
	PostID uuid.UUID `json:"postId"`
	By     string    `json:"by"`
}
