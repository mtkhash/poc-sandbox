// Package media は、投稿に添える画像（day55）。画像の本体は Go を通さず、ブラウザがストレージへ直に置く。
// Go がするのは「誰が・どの場所に・何バイトまで・いつまでに置けるか」を決めて署名すること（presigned URL）。
// 署名はストレージに問い合わせず、手元の鍵で計算するだけ（ステップ1）。
// 置かれた物は信じない。隔離の置き場所（incoming）から Go が読んで確かめ、合格した物だけを公開の置き場所（media）へ移す（ステップ2）
package media

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"time"

	"sns-api/internal/shared/caller"

	"github.com/google/uuid"
)

var (
	ErrType        = errors.New("type not allowed") // 受け付けない種類（SVG・HTML などはスクリプトが動きうるので受けない）
	ErrTooLarge    = errors.New("too large")
	ErrNotFound    = errors.New("not found")    // ない、または他人の切符（ある事も教えない）
	ErrNotUploaded = errors.New("not uploaded") // まだ置かれていない
	ErrNotImage    = errors.New("not an image") // 中身が受け付ける種類の画像ではない
	ErrChanged     = errors.New("changed")      // 確かめている間に差し替えられた
	ErrExpired     = errors.New("expired")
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

// Record は、表に残す切符
type Record struct {
	ID, Owner   uuid.UUID
	Size        int64
	State       string // pending・ready・rejected
	ContentType string // ready の時だけ。中身から決めた種類
	ExpiresAt   time.Time
}

// Media は、確かめて公開の置き場所に移した画像
type Media struct {
	ID          uuid.UUID
	Key         string
	ContentType string
	Size        int64
}

// Object は、置かれた物の目印。ETag は中身が変われば変わる
type Object struct {
	Size int64
	ETag string
}

// Storage は、ストレージへの口。実装は adapter/s3
type Storage interface {
	// PresignPut は、key に contentType・size ちょうどで PUT してよい URL
	PresignPut(ctx context.Context, key, contentType string, size int64, ttl time.Duration) (Signed, error)
	// PresignPost は、key に contentType・maxSize 以下でフォームの POST をしてよい送り先
	PresignPost(ctx context.Context, key, contentType string, maxSize int64, ttl time.Duration) (Signed, error)
	// Stat は、隔離の置き場所の物の目印。なければ ErrNotUploaded
	Stat(ctx context.Context, key string) (Object, error)
	// ReadHead は、隔離の置き場所の物の先頭 n バイト。etag が違えば ErrChanged
	ReadHead(ctx context.Context, key, etag string, n int64) ([]byte, error)
	// Publish は、隔離の置き場所から公開の置き場所へ、Content-Type を付け直して写す。etag が空でなく、違えば ErrChanged
	Publish(ctx context.Context, from, etag, to, contentType string) error
	// Discard は、隔離の置き場所から消す
	Discard(ctx context.Context, key string) error
}

// Uploads は、表に対する口。実装は adapter/pg
type Uploads interface {
	Create(ctx context.Context, r Record) error
	Get(ctx context.Context, id uuid.UUID) (Record, error) // なければ ErrNotFound
	MarkReady(ctx context.Context, id uuid.UUID, contentType string, size int64) error
	MarkRejected(ctx context.Context, id uuid.UUID) error
}

// Lab は、実験用の口（環境変数を付けた時だけ）。確かめてから写すまでの間に止まる・ETag を条件にしない
type Lab struct {
	Pause     time.Duration
	NoIfMatch bool
}

type Service struct {
	Storage Storage
	Uploads Uploads
	MaxSize int64         // 1枚の上限（バイト）
	TTL     time.Duration // 署名の期限
	Now     func() time.Time
	Lab     Lab
}

func incomingKey(owner, id uuid.UUID) string { return owner.String() + "/" + id.String() }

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
	key := incomingKey(me.ID, id)
	put, err := s.Storage.PresignPut(ctx, key, contentType, size, s.TTL)
	if err != nil {
		return Upload{}, err
	}
	post, err := s.Storage.PresignPost(ctx, key, contentType, s.MaxSize, s.TTL)
	if err != nil {
		return Upload{}, err
	}
	exp := s.Now().Add(s.TTL)
	if err := s.Uploads.Create(ctx, Record{ID: id, Owner: me.ID, Size: size, State: "pending", ExpiresAt: exp}); err != nil {
		return Upload{}, err
	}
	return Upload{ID: id, Key: key, ExpiresAt: exp, Put: put, Post: post}, nil
}

// sniffLen は、種類を決めるのに読む先頭のバイト数
const sniffLen = 512

// Sniff は、先頭のバイト（マジックバイト）から種類を決める。受け付けない種類なら ""
func Sniff(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		return "image/jpeg"
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "image/webp"
	}
	return ""
}

var exts = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp"}

// Complete は、置かれた物を確かめ、合格なら公開の置き場所へ移す。2回目以降は同じ結果を返す
func (s *Service) Complete(ctx context.Context, me caller.Caller, id uuid.UUID) (Media, error) {
	r, err := s.Uploads.Get(ctx, id)
	if err != nil {
		return Media{}, err
	}
	if r.Owner != me.ID {
		return Media{}, ErrNotFound
	}
	from := incomingKey(r.Owner, id)
	switch r.State {
	case "ready":
		return Media{ID: id, Key: from + exts[r.ContentType], ContentType: r.ContentType, Size: r.Size}, nil
	case "rejected":
		return Media{}, ErrNotImage
	}
	obj, err := s.Storage.Stat(ctx, from)
	if errors.Is(err, ErrNotUploaded) && s.Now().After(r.ExpiresAt) {
		return Media{}, ErrExpired
	}
	if err != nil {
		return Media{}, err
	}
	// 種類は名乗った値ではなく、中身の先頭で決める。読むのは先頭だけ（ETag を条件に、確かめた物と同じ物を読む）
	head, err := s.Storage.ReadHead(ctx, from, obj.ETag, sniffLen)
	if err != nil {
		return Media{}, err
	}
	ct := Sniff(head)
	if ct == "" {
		if err := s.Storage.Discard(ctx, from); err != nil {
			return Media{}, err
		}
		if err := s.Uploads.MarkRejected(ctx, id); err != nil {
			return Media{}, err
		}
		return Media{}, ErrNotImage
	}
	if s.Lab.Pause > 0 {
		time.Sleep(s.Lab.Pause) // 実験用（ステップ2）。確かめてから写すまでの隙間を広げる
	}
	// 確かめた物（ETag）と同じ時だけ写す。差し替えられていれば ErrChanged（ステップ2の TOCTOU）
	etag := obj.ETag
	if s.Lab.NoIfMatch {
		etag = ""
	}
	to := from + exts[ct]
	if err := s.Storage.Publish(ctx, from, etag, to, ct); err != nil {
		return Media{}, err
	}
	if err := s.Storage.Discard(ctx, from); err != nil {
		return Media{}, err
	}
	if err := s.Uploads.MarkReady(ctx, id, ct, obj.Size); err != nil {
		return Media{}, err
	}
	return Media{ID: id, Key: to, ContentType: ct, Size: obj.Size}, nil
}
