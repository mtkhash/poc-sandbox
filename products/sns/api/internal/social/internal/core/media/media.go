// Package media は、投稿に添える画像（day55）。画像の本体は Go を通さず、ブラウザがストレージへ直に置く。
// Go がするのは「誰が・どの場所に・何バイトまで・いつまでに置けるか」を決めて署名すること（presigned URL）。
// 署名はストレージに問い合わせず、手元の鍵で計算するだけ（ステップ1）
package media

import (
	"context"
	"errors"
	"slices"
	"time"

	"sns-api/internal/shared/caller"

	"github.com/google/uuid"
)

var (
	ErrType     = errors.New("type not allowed") // 受け付けない種類（SVG・HTML などはスクリプトが動きうるので受けない）
	ErrTooLarge = errors.New("too large")
)

// Types は、受け付ける種類。名乗るだけの値なので、中身は置かれた後で確かめる（ステップ2）
var Types = []string{"image/jpeg", "image/png", "image/webp"}

// Signed は、署名した送り先。PUT なら Headers を付けて本体を送り、POST なら Fields をフォームに並べて最後に file を送る
type Signed struct {
	URL     string
	Headers map[string]string
	Fields  map[string]string
}

// Upload は、1つの画像を置くための切符。Key は Go が決める（利用者に選ばせないので、他人の場所に置けない）
type Upload struct {
	ID        uuid.UUID
	Key       string
	ExpiresAt time.Time
	Put       Signed
	Post      Signed
}

// Storage は、ストレージへの口。実装は adapter/s3
type Storage interface {
	// PresignPut は、key に contentType・size ちょうどで PUT してよい URL
	PresignPut(ctx context.Context, key, contentType string, size int64, ttl time.Duration) (Signed, error)
	// PresignPost は、key に contentType・maxSize 以下でフォームの POST をしてよい送り先
	PresignPost(ctx context.Context, key, contentType string, maxSize int64, ttl time.Duration) (Signed, error)
}

type Service struct {
	Storage Storage
	MaxSize int64         // 1枚の上限（バイト）
	TTL     time.Duration // 署名の期限
	Now     func() time.Time
}

// NewUpload は、置き場所を決めて PUT と POST の両方の形で署名する（ステップ1で2つを比べる）
func (s *Service) NewUpload(ctx context.Context, me caller.Caller, contentType string, size int64) (Upload, error) {
	if !slices.Contains(Types, contentType) {
		return Upload{}, ErrType
	}
	if size < 1 || size > s.MaxSize {
		return Upload{}, ErrTooLarge
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Upload{}, err
	}
	// 隔離の置き場所（incoming のバケツ）の中の場所。持ち主ごとに分ける
	key := me.ID.String() + "/" + id.String()
	put, err := s.Storage.PresignPut(ctx, key, contentType, size, s.TTL)
	if err != nil {
		return Upload{}, err
	}
	post, err := s.Storage.PresignPost(ctx, key, contentType, s.MaxSize, s.TTL)
	if err != nil {
		return Upload{}, err
	}
	return Upload{ID: id, Key: key, ExpiresAt: s.Now().Add(s.TTL), Put: put, Post: post}, nil
}
