// Package media は、投稿に添える画像（day55）。画像の本体は Go を通さず、ブラウザがストレージへ直に置く。
// Go がするのは「誰が・どの場所に・何バイトまで・いつまでに置けるか」を決めて署名すること（presigned URL）。
// 署名はストレージに問い合わせず、手元の鍵で計算するだけ（ステップ1）。
// 置かれた物は信じない。隔離の置き場所（incoming）から Go が読んで確かめ、合格した物だけを公開の置き場所（media）へ移す（ステップ2）。
// 移すのは元のファイルではなく、展開して縮めて書き直した物（ステップ3）。元のピクセル以外は残らない
package media

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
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
	// ErrTooManyPixels は、寸法が大きすぎる（展開するとメモリを食いつぶす。デコード爆弾）
	ErrTooManyPixels = errors.New("too many pixels")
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
	ID, Owner     uuid.UUID
	Size          int64
	State         string // pending・ready・rejected・attached（投稿に付けた）・deleting（消すと決めた）
	ContentType   string // ready の時だけ。書き直した物の種類
	Width, Height int
	ExpiresAt     time.Time
}

// Media は、確かめて公開の置き場所に書き直した画像
type Media struct {
	ID            uuid.UUID
	ContentType   string // 書き直した物の種類
	Size          int64  // 置かれた元の大きさ
	Width, Height int    // 表示用の寸法
}

// Size は、書き直す大きさ（長い辺の画素）
type Size struct {
	Name     string
	LongEdge int
}

// Sizes は、作る物。表示用とサムネイル
var Sizes = []Size{{"display", 2048}, {"thumb", 400}}

// Rendition は、書き直した1つ
type Rendition struct {
	Name          string
	ContentType   string
	Width, Height int
	Data          []byte
}

// Processor は、展開して縮め、書き直す口。実装は adapter/imaging。展開できなければ ErrNotImage、寸法が大きすぎれば ErrTooManyPixels
type Processor interface {
	Process(ctx context.Context, data []byte, contentType string, sizes []Size) ([]Rendition, error)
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
	// Read は、隔離の置き場所の物の全体（max バイトまで）。etag が空でなく、違えば ErrChanged
	Read(ctx context.Context, key, etag string, max int64) ([]byte, error)
	// PutMedia は、公開の置き場所に書く
	PutMedia(ctx context.Context, key, contentType string, data []byte) error
	// Discard は、隔離の置き場所から消す
	Discard(ctx context.Context, key string) error
	// PresignGet は、公開の置き場所の key を、at から ttl の間だけ読める URL（ステップ6）
	PresignGet(ctx context.Context, key string, at time.Time, ttl time.Duration) (string, error)
	// DeleteMedia は、公開の置き場所から消す。なくてもエラーにしない（S3 の削除は冪等）
	DeleteMedia(ctx context.Context, key string) error
}

// Uploads は、表に対する口。実装は adapter/pg
type Uploads interface {
	Create(ctx context.Context, r Record) error
	Get(ctx context.Context, id uuid.UUID) (Record, error) // なければ ErrNotFound
	MarkReady(ctx context.Context, id uuid.UUID, m Media) error
	MarkRejected(ctx context.Context, id uuid.UUID) error
	// Claim は、消す物を deleting にして返す（ステップ5）。before より前に作った pending・ready・rejected と、
	// もう deleting の物（投稿を消した時に付く・前に消し損ねた物）。limit 件まで
	Claim(ctx context.Context, before time.Time, limit int) ([]Record, error)
	// Delete は、deleting の行を消す
	Delete(ctx context.Context, id uuid.UUID) error
}

// Lab は、実験用の口（環境変数を付けた時だけ）。読んでから書くまでの間に止まる・ETag を条件にしない
type Lab struct {
	Pause     time.Duration
	NoIfMatch bool
}

type Service struct {
	Storage   Storage
	Uploads   Uploads
	Processor Processor
	MaxSize   int64         // 1枚の上限（バイト）
	TTL       time.Duration // 署名の期限
	Now       func() time.Time
	Lab       Lab
	// URLWindow は、読む URL の署名の時刻を丸める区切り。URLTTL はその期限（ステップ6）。
	// 区切りの中では同じ URL になり、ブラウザのキャッシュが効く。期限は「区切り + BFF の作り置きの最長」にして、作り置きから出しても切れないようにする
	URLWindow, URLTTL time.Duration
	// UnusedAfter は、complete しても投稿に付けなかった画像（と、置かれなかった・断った切符）を残す長さ（ステップ5）
	UnusedAfter time.Duration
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

var exts = map[string]string{"image/jpeg": ".jpg", "image/png": ".png"}

// MediaKey は、公開の置き場所の中の場所（<持ち主>/<id>/<display か thumb>.<拡張子>）
func MediaKey(owner, id uuid.UUID, name, contentType string) string {
	return owner.String() + "/" + id.String() + "/" + name + exts[contentType]
}

// Complete は、置かれた物を確かめ、合格なら書き直して公開の置き場所へ置く。2回目以降は同じ結果を返す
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
		return Media{ID: id, ContentType: r.ContentType, Size: r.Size, Width: r.Width, Height: r.Height}, nil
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
	// 種類は名乗った値ではなく、中身の先頭で決める。画像でなければ、全体を読む前に断る（ステップ2）
	head, err := s.Storage.ReadHead(ctx, from, obj.ETag, sniffLen)
	if err != nil {
		return Media{}, err
	}
	ct := Sniff(head)
	if ct == "" {
		return Media{}, s.reject(ctx, id, from, ErrNotImage)
	}
	// 全体を1回だけ読み、そのバイト列から書き直す。確かめた物と公開する物が同じになる（ステップ3。ステップ2の写す前の差し替えがなくなる）
	etag := obj.ETag
	if s.Lab.NoIfMatch {
		etag = ""
	}
	data, err := s.Storage.Read(ctx, from, etag, s.MaxSize)
	if err != nil {
		return Media{}, err
	}
	if s.Lab.Pause > 0 {
		time.Sleep(s.Lab.Pause) // 実験用（ステップ2・3）。読んでから書くまでの隙間を広げる
	}
	out, err := s.Processor.Process(ctx, data, ct, Sizes)
	if errors.Is(err, ErrNotImage) || errors.Is(err, ErrTooManyPixels) {
		return Media{}, s.reject(ctx, id, from, err)
	}
	if err != nil {
		return Media{}, err
	}
	for _, o := range out {
		if err := s.Storage.PutMedia(ctx, MediaKey(r.Owner, id, o.Name, o.ContentType), o.ContentType, o.Data); err != nil {
			return Media{}, err
		}
	}
	if err := s.Storage.Discard(ctx, from); err != nil {
		return Media{}, err
	}
	m := Media{ID: id, ContentType: out[0].ContentType, Size: int64(len(data)), Width: out[0].Width, Height: out[0].Height}
	if err := s.Uploads.MarkReady(ctx, id, m); err != nil {
		return Media{}, err
	}
	return m, nil
}

// reject は、隔離の置き場所から消し、表を rejected にして、cause を返す
func (s *Service) reject(ctx context.Context, id uuid.UUID, key string, cause error) error {
	if err := s.Storage.Discard(ctx, key); err != nil {
		return err
	}
	if err := s.Uploads.MarkRejected(ctx, id); err != nil {
		return err
	}
	return cause
}

// Sweep は、どの投稿にも付いていない画像を消す（day55 ステップ5）。DB とストレージは1つのトランザクションにできないので、
// 行を deleting にしてから（消すと決めた印）ストレージを消し、最後に行を消す。ストレージで失敗したら行は deleting のまま残り、
// 次に回った時にやり直す。逆（行を先に消す）だと、ストレージで失敗した物は記録がなくなり、二度と見つけられない
func (s *Service) Sweep(ctx context.Context) (deleted, failed int, err error) {
	rs, err := s.Uploads.Claim(ctx, s.Now().Add(-s.UnusedAfter), 100)
	if err != nil {
		return 0, 0, err
	}
	for _, r := range rs {
		if err := s.purge(ctx, r); err != nil {
			slog.WarnContext(ctx, "画像を消せませんでした。次に回った時にやり直します", "id", r.ID, "err", err)
			failed++
			continue
		}
		deleted++
	}
	return deleted, failed, nil
}

func (s *Service) purge(ctx context.Context, r Record) error {
	// 隔離の置き場所の元（complete の前なら残っている）と、書き直した物の両方。ない物を消してもエラーにならない
	if err := s.Storage.Discard(ctx, incomingKey(r.Owner, r.ID)); err != nil {
		return err
	}
	if r.ContentType != "" {
		for _, sz := range Sizes {
			if err := s.Storage.DeleteMedia(ctx, MediaKey(r.Owner, r.ID, sz.Name, r.ContentType)); err != nil {
				return err
			}
		}
	}
	return s.Uploads.Delete(ctx, r.ID)
}

// Run は、every ごとに Sweep を回す。ctx が終わると止まる
func (s *Service) Run(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		start := time.Now()
		deleted, failed, err := s.Sweep(ctx)
		if err != nil {
			slog.WarnContext(ctx, "使われていない画像を探せませんでした", "err", err)
			continue
		}
		if deleted+failed > 0 {
			slog.InfoContext(ctx, "unused media swept", "deleted", deleted, "failed", failed, "ms", time.Since(start).Milliseconds())
		}
	}
}

// URLs は、投稿を見てよい人に渡す、表示用とサムネイルの URL（ステップ6）。見てよいかは、投稿を読む SQL が先に決めている。
// 渡した URL は期限（URLTTL）まで誰でも使える。フォローを外されても、それまでは止められない（署名した URL の限界）
func (s *Service) URLs(ctx context.Context, owner, id uuid.UUID, contentType string) (display, thumb string, err error) {
	at := s.Now().Truncate(s.URLWindow)
	if display, err = s.Storage.PresignGet(ctx, MediaKey(owner, id, "display", contentType), at, s.URLTTL); err != nil {
		return "", "", err
	}
	thumb, err = s.Storage.PresignGet(ctx, MediaKey(owner, id, "thumb", contentType), at, s.URLTTL)
	return display, thumb, err
}
