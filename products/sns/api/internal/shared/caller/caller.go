// Package caller は、リクエストを送った人（ログインしている人）。core のどの機能も、この形で受け取る（day35）
package caller

import "github.com/google/uuid"

type Caller struct {
	ID   uuid.UUID
	Name string
}
