// Package post は、投稿・いいね・タイムライン・部品としての投稿（day25・day25 ステップ4・day28）。day35 で core に移した。
// 見える範囲（鍵アカウントの投稿は承認されたフォロワーだけ）の決まりは、問い合わせの絞り込みなので adapter/pg の SQL にある
package post

import (
	"context"
	"crypto/sha256"
	"errors"
	"log/slog"
	"time"

	"sns-api/internal/shared/caller"
	"sns-api/internal/social/internal/core/ai"
	"sns-api/internal/social/internal/core/notice"

	"github.com/google/uuid"
)

var (
	ErrNotFound  = errors.New("not found") // ない、または見えない（鍵アカウントの投稿は、id を知っていても「ある」と教えない）
	ErrForbidden = errors.New("forbidden") // 見えるが、自分の投稿ではない
	ErrPrivate   = errors.New("private")   // 鍵アカウントで、承認されていない
	// 添える画像（day55 ステップ5）。他人の・complete の前の・ない画像は、区別せずに ErrMediaUnusable（他人の画像が「ある」ことを教えない）
	ErrMediaUnusable = errors.New("media unusable")
	ErrMediaInUse    = errors.New("media in use") // もうほかの投稿に付いている
	// 同じ Idempotency-Key で、本文か画像が1回目と違う（day81 ステップ4）
	ErrKeyReused = errors.New("idempotency key reused")
)

// Request は、投稿の Idempotency-Key と、中身（本文と画像の id）のハッシュ（day81 ステップ4）。Key が空なら、毎回新しく作る
type Request struct {
	Key         string
	Fingerprint []byte
}

func fingerprint(body string, media []uuid.UUID) []byte {
	h := sha256.New()
	h.Write([]byte(body))
	for _, m := range media {
		h.Write([]byte{0})
		h.Write(m[:])
	}
	return h.Sum(nil)
}

// BlockedError は、判定が block で、載せなかったこと
type BlockedError struct {
	Reason     string
	Categories []string
}

func (e *BlockedError) Error() string { return "blocked: " + e.Reason }

type Post struct {
	ID        uuid.UUID
	Body      string
	CreatedAt time.Time
	Author    Author
	Likes     Likes
	Media     []Media // 添えた順（day55）
}

// Media は、投稿に添えた画像。寸法は表示用の物
type Media struct {
	ID, Owner     uuid.UUID
	ContentType   string
	Width, Height int
}

type Author struct{ Name, DisplayName string }

type Likes struct {
	Count int
	ByMe  bool
}

// Entry は、部品としての投稿（書いた人の名前・いいねは付けない）
type Entry struct {
	ID, AuthorID uuid.UUID
	Body         string
	CreatedAt    time.Time
}

type LikePart struct {
	PostID uuid.UUID
	Count  int
	ByMe   bool
}

// Page は、1ページ分と、次のページがあればその先頭に使うカーソル（このページの最後の投稿の id。UUIDv7 なので id の順 = 時刻の順）
type Page[T any] struct {
	Items []T
	Next  *uuid.UUID
}

// Moderation は、投稿に残す判定の記録。verdict は ok・review・unchecked（判定し直して block になると隠す。day67 ステップ3）
type Moderation struct {
	Verdict    string
	Categories []string
	Reason     string
	Model      string
}

// Posts は、表に対する口。実装は adapter/pg。一覧は limit+1 件まで返してよい（余りがあれば次のページがある）
type Posts interface {
	// Create は、投稿と判定の記録と添える画像を1つのトランザクションで入れる（判定のない投稿・画像の欠けた投稿を残さない）。
	// media は author の ready の画像だけ。そうでなければ ErrMediaUnusable、ほかの投稿に付いていれば ErrMediaInUse。書いた本人から見た投稿を返す
	// req.Key があれば、鍵を投稿と同じトランザクションで残す。同時に同じ鍵が来た時は、後の方が先の確定を待って、先の投稿を返す
	// （中身が違えば ErrKeyReused）
	Create(ctx context.Context, author uuid.UUID, body string, media []uuid.UUID, mod Moderation, req Request) (Post, error)
	// ByRequest は、author が key で作った投稿と、その時の中身のハッシュ。なければ ErrNotFound（day81 ステップ4）
	ByRequest(ctx context.Context, author uuid.UUID, key string) (Post, []byte, error)
	Get(ctx context.Context, viewer *uuid.UUID, id uuid.UUID) (Post, error)         // 見えなければ ErrNotFound
	Author(ctx context.Context, viewer *uuid.UUID, id uuid.UUID) (uuid.UUID, error) // 見える投稿の書いた人。見えなければ ErrNotFound
	Delete(ctx context.Context, id uuid.UUID) error
	// Like は、見える投稿にだけできる。書いた人の名前を返す（作り置きを消す札に使う）。見えなければ ErrNotFound
	Like(ctx context.Context, viewer, post uuid.UUID, on bool) (LikeResult, error)
	Timeline(ctx context.Context, viewer uuid.UUID, limit int, before *uuid.UUID) ([]Post, error) // 自分と承認済みのフォロー先の投稿。新しい順
	UserPosts(ctx context.Context, viewer *uuid.UUID, author uuid.UUID, limit int, before *uuid.UUID) ([]Post, error)
	// Visibility は、name の人の id と、見ている人がその人の投稿を読めるかを返す。いなければ ErrNotFound
	Visibility(ctx context.Context, viewer *uuid.UUID, name string) (id uuid.UUID, canSee bool, err error)
	Entries(ctx context.Context, viewer uuid.UUID, limit int, before *uuid.UUID) ([]Entry, error)
	LikeParts(ctx context.Context, viewer *uuid.UUID, ids []uuid.UUID) ([]LikePart, error) // 見える投稿の分だけ
}

// Moderator は、投稿を載せる前の判定の口。*ai.Service が満たす。AI を呼べない設定でも nil にはしない（ErrDisabled が返る）
type Moderator interface {
	Moderate(ctx context.Context, body string) (ai.Moderation, error)
}

// Notifier は、データが変わった時に、BFF の作り置きを消す知らせの口
type Notifier interface {
	Invalidate(ctx context.Context, users, posts []string)
}

// LikeResult は、いいねした投稿の書いた人と、いいねが今回で変わったか（同じいいねの2回目は false）
type LikeResult struct {
	AuthorID uuid.UUID
	Author   string
	Changed  bool
}

// Publisher は、利用者宛ての知らせを出す口（day56）。待たずに返る。届かなくても書き込みは成功させる
type Publisher interface {
	Publish(ctx context.Context, to uuid.UUID, ev notice.Event)
}

type Service struct {
	Posts     Posts
	Moderator Moderator
	Notify    Notifier
	Events    Publisher // nil なら知らせない
	Rechecks  Rechecks  // 判定し直す係（day67 ステップ3）。nil なら回さない
}

// Create は、判定してから載せる（day28 ステップ2）。AI を呼べない時は、判定せずに載せて unchecked で残す（ステップ4）。block は載せない
func (s *Service) Create(ctx context.Context, me caller.Caller, body string, media ...uuid.UUID) (Post, error) {
	return s.CreateOnce(ctx, me, "", body, media...)
}

// CreateOnce は、key（Idempotency-Key）が同じなら、2回目からは新しく作らずに1回目の投稿を返す（day81 ステップ4）。
// 届いたのに返事が切れた・JS の前に押し直した、の送り直しを1つにまとめる。判定（AI）も2回目は呼ばない
func (s *Service) CreateOnce(ctx context.Context, me caller.Caller, key, body string, media ...uuid.UUID) (Post, error) {
	req := Request{Key: key}
	if key != "" {
		req.Fingerprint = fingerprint(body, media)
		p, fp, err := s.Posts.ByRequest(ctx, me.ID, key)
		switch {
		case err == nil && string(fp) == string(req.Fingerprint):
			return p, nil
		case err == nil:
			return Post{}, ErrKeyReused
		case !errors.Is(err, ErrNotFound):
			return Post{}, err
		}
	}
	mod := Moderation{Verdict: "unchecked"}
	m, err := s.Moderator.Moderate(ctx, body)
	switch {
	case errors.Is(err, ai.ErrDisabled):
	case err != nil:
		slog.WarnContext(ctx, "判定せずに載せます", "err", err)
	case m.Verdict == "block":
		slog.InfoContext(ctx, "moderation block", "categories", m.Categories)
		return Post{}, &BlockedError{Reason: m.Reason, Categories: m.Categories}
	default:
		mod = Moderation{Verdict: m.Verdict, Categories: m.Categories, Reason: m.Reason, Model: m.Model}
	}
	p, err := s.Posts.Create(ctx, me.ID, body, media, mod, req)
	if err != nil {
		return Post{}, err
	}
	s.Notify.Invalidate(ctx, []string{me.Name}, []string{me.Name})
	return p, nil
}

func (s *Service) Get(ctx context.Context, viewer *uuid.UUID, id uuid.UUID) (Post, error) {
	return s.Posts.Get(ctx, viewer, id)
}

// Delete は、自分の投稿だけ消せる
func (s *Service) Delete(ctx context.Context, me caller.Caller, id uuid.UUID) error {
	author, err := s.Posts.Author(ctx, &me.ID, id)
	if err != nil {
		return err
	}
	if author != me.ID {
		return ErrForbidden
	}
	if err := s.Posts.Delete(ctx, id); err != nil {
		return err
	}
	s.Notify.Invalidate(ctx, []string{me.Name}, []string{me.Name})
	return nil
}

func (s *Service) Like(ctx context.Context, me caller.Caller, id uuid.UUID, on bool) error {
	r, err := s.Posts.Like(ctx, me.ID, id, on)
	if err != nil {
		return err
	}
	s.Notify.Invalidate(ctx, nil, []string{r.Author})
	// 付いた時だけ、書いた人に知らせる（day56 ステップ1）。外した時・2回目・自分の投稿には知らせない
	if on && r.Changed && r.AuthorID != me.ID && s.Events != nil {
		s.Events.Publish(ctx, r.AuthorID, notice.Event{Type: "like", Data: notice.Like{PostID: id, By: me.Name}})
	}
	return nil
}

func (s *Service) Timeline(ctx context.Context, me caller.Caller, limit int, before *uuid.UUID) (Page[Post], error) {
	posts, err := s.Posts.Timeline(ctx, me.ID, limit, before)
	if err != nil {
		return Page[Post]{}, err
	}
	return paginate(posts, limit, func(p Post) uuid.UUID { return p.ID }), nil
}

// UserPosts は、name の人の投稿。鍵アカウントがあること自体はプロフィールで誰でも分かるので、404 で隠さず ErrPrivate にする（day23 のステップ3と同じ考え方）
func (s *Service) UserPosts(ctx context.Context, viewer *uuid.UUID, name string, limit int, before *uuid.UUID) (Page[Post], error) {
	id, canSee, err := s.Posts.Visibility(ctx, viewer, name)
	if err != nil {
		return Page[Post]{}, err
	}
	if !canSee {
		return Page[Post]{}, ErrPrivate
	}
	posts, err := s.Posts.UserPosts(ctx, viewer, id, limit, before)
	if err != nil {
		return Page[Post]{}, err
	}
	return paginate(posts, limit, func(p Post) uuid.UUID { return p.ID }), nil
}

func (s *Service) Entries(ctx context.Context, me caller.Caller, limit int, before *uuid.UUID) (Page[Entry], error) {
	entries, err := s.Posts.Entries(ctx, me.ID, limit, before)
	if err != nil {
		return Page[Entry]{}, err
	}
	return paginate(entries, limit, func(e Entry) uuid.UUID { return e.ID }), nil
}

func (s *Service) LikeParts(ctx context.Context, viewer *uuid.UUID, ids []uuid.UUID) ([]LikePart, error) {
	return s.Posts.LikeParts(ctx, viewer, ids)
}

// paginate は、limit+1 件読んで、余りがあれば次のページがあるとみなす
func paginate[T any](items []T, limit int, id func(T) uuid.UUID) Page[T] {
	if len(items) <= limit {
		return Page[T]{Items: items}
	}
	items = items[:limit]
	next := id(items[limit-1])
	return Page[T]{Items: items, Next: &next}
}
