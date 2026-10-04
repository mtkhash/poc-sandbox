package main

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"
)

type Link struct {
	Code      string    `json:"code"`
	URL       string    `json:"url"`
	Clicks    int64     `json:"clicks"`
	CreatedAt time.Time `json:"createdAt"`
	// 有効期限（day11）。nilなら無期限で、JSONでは null になる
	ExpiresAt *time.Time `json:"expiresAt"`
}

// 期限切れか。期限ちょうどの時刻も期限切れとして扱う（PostgreSQL版の expires_at > now() と合わせる）
func (l *Link) expired(now time.Time) bool {
	return l.ExpiresAt != nil && !now.Before(*l.ExpiresAt)
}

var (
	ErrNotFound      = errors.New("link not found")
	ErrCodeDuplicate = errors.New("code already exists")
)

// 保存先の抽象。ハンドラーはこれだけに依存するので、メモリ版とPostgreSQL版を差し替えられる
type Store interface {
	// expiresAtがnilなら無期限
	Create(ctx context.Context, code, url string, expiresAt *time.Time) (Link, error)
	// 期限切れでまだ消されていない行も含める（バッチが消すまで一覧に残る様子を見られるように）
	List(ctx context.Context) ([]Link, error)
	Delete(ctx context.Context, code string) error
	// コードに対応するURLを返し、クリック数を+1する。期限切れなら（行が残っていても）ErrNotFound。
	// バッチが走ったかどうかで結果が変わらないよう、期限切れの判定はバッチに任せずここで行う
	Resolve(ctx context.Context, code string) (string, error)
}

// メモリ上に保存する実装。プロセスが終了するとデータは消える
type MemoryStore struct {
	mu    sync.Mutex
	links map[string]*Link
	order []string // 作成順のコード。mapは順序を持たないので別に覚えておく
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{links: map[string]*Link{}}
}

func (s *MemoryStore) Create(_ context.Context, code, url string, expiresAt *time.Time) (Link, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.links[code]; ok {
		return Link{}, ErrCodeDuplicate
	}
	l := &Link{Code: code, URL: url, CreatedAt: time.Now().UTC(), ExpiresAt: expiresAt}
	s.links[code] = l
	s.order = append(s.order, code)
	return *l, nil
}

func (s *MemoryStore) List(_ context.Context) ([]Link, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// 作成日時で並べると同時刻の時に順序がぶれるので、作成順を逆にたどって新しい順にする
	links := make([]Link, 0, len(s.order))
	for _, code := range slices.Backward(s.order) {
		links = append(links, *s.links[code])
	}
	return links, nil
}

func (s *MemoryStore) Delete(_ context.Context, code string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.links[code]; !ok {
		return ErrNotFound
	}
	delete(s.links, code)
	s.order = slices.DeleteFunc(s.order, func(c string) bool { return c == code })
	return nil
}

func (s *MemoryStore) Resolve(_ context.Context, code string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.links[code]
	if !ok || l.expired(time.Now()) {
		return "", ErrNotFound
	}
	l.Clicks++
	return l.URL, nil
}
