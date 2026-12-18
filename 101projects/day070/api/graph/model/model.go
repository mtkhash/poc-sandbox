package model

import (
	"time"

	"github.com/google/uuid"
)

// Comment は生成せず手で書く。Comment.post の resolver が親の投稿を引くのに PostID が要る（スキーマには出さない）
type Comment struct {
	ID         uuid.UUID `json:"id"`
	PostID     uuid.UUID `json:"-"`
	Body       string    `json:"body"`
	AuthorName string    `json:"authorName"`
	CreatedAt  time.Time `json:"createdAt"`
}
