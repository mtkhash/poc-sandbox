// Package apikey は、API キーの発行・一覧・取り消し（day27 ステップ1）。day35 で core に移した。
// 外の利用者（自分のスクリプト・他社のシステム）が、本人の代わりに呼ぶための長く使う印。JWT（5分）と違い、期限を置かず、取り消せばその次のリクエストから使えない。
// 代わりに、来るたびに DB を引く（その確かめは、認証のミドルウェア〔package main〕が受け持つ）
package apikey

import (
	"context"
	"errors"
	"slices"
	"time"

	"sns-api/internal/account/internal/core/token"
	"sns-api/internal/shared/caller"

	"github.com/google/uuid"
)

// Prefix は、キーの頭に付ける印。JWT（eyJ で始まる）と見分け、漏れた時に secret scanning などで見つけやすくする
const Prefix = "sns_"

var ErrNotFound = errors.New("not found") // ない、または他人のキー

// ErrInvalid は、取り消された・知らないキー
var ErrInvalid = errors.New("API キーが正しくありません（取り消された・知らないキー）")

// Owner は、キーの持ち主と範囲。認証のミドルウェアが「誰か」を決めるのに使う
type Owner struct {
	KeyID, UserID uuid.UUID
	Name          string
	Scopes        []string
}

type Key struct {
	ID         uuid.UUID
	Name       string
	Prefix     string // 一覧で見分けるための先頭
	Scopes     []string
	CreatedAt  time.Time
	LastUsedAt *time.Time
	RevokedAt  *time.Time
}

// Keys は、表に対する口。DB にはキーの SHA-256 と、一覧で見分けるための先頭だけを置く
type Keys interface {
	Create(ctx context.Context, user uuid.UUID, name, prefix string, hash []byte, scopes []string) (Key, error)
	List(ctx context.Context, user uuid.UUID) ([]Key, error)
	// Revoke は、自分のキーだけ取り消す（もう取り消していても何もしない）。他人のキーの id は、ないものと同じ ErrNotFound
	Revoke(ctx context.Context, user, id uuid.UUID) error
	// Owner は、キーのハッシュから持ち主を引く（取り消し済み・知らないキーは ErrInvalid）
	Owner(ctx context.Context, hash []byte) (Owner, error)
}

type Service struct{ Keys Keys }

func (s *Service) List(ctx context.Context, me caller.Caller) ([]Key, error) {
	return s.Keys.List(ctx, me.ID)
}

// Create は、キーを作る。キーそのものは、この応答でしか返さない（DB にはハッシュしか置かない）
func (s *Service) Create(ctx context.Context, me caller.Caller, name string, scopes []string) (Key, string, error) {
	scopes = slices.Clone(scopes)
	slices.Sort(scopes)
	raw, _ := token.New() // 印＋32バイトのランダムな値
	secret := Prefix + raw
	k, err := s.Keys.Create(ctx, me.ID, name, secret[:len(Prefix)+8], token.Hash(secret), scopes)
	return k, secret, err
}

func (s *Service) Revoke(ctx context.Context, me caller.Caller, id uuid.UUID) error {
	return s.Keys.Revoke(ctx, me.ID, id)
}

// Authenticate は、リクエストで来たキーの持ち主を返す
func (s *Service) Authenticate(ctx context.Context, raw string) (Owner, error) {
	return s.Keys.Owner(ctx, token.Hash(raw))
}
