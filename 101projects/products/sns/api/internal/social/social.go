// Package social は、ソーシャルのモジュールの口（day36）。何を見せるか（プロフィール・フォロー・投稿・いいね・AI の判定と要約）を持つ。
// 中身（core・adapter）は social/internal の下にあり、Go のコンパイラが、このパッケージの外からの import を止める
package social

import (
	"context"
	"log/slog"
	"time"

	"sns-api/internal/shared/datakey"
	"sns-api/internal/shared/httpenv"
	"sns-api/internal/social/internal/adapter/claude"
	"sns-api/internal/social/internal/adapter/httpapi"
	"sns-api/internal/social/internal/adapter/imaging"
	"sns-api/internal/social/internal/adapter/live"
	"sns-api/internal/social/internal/adapter/pg"
	"sns-api/internal/social/internal/adapter/s3"
	"sns-api/internal/social/internal/core/ai"
	"sns-api/internal/social/internal/core/erase"
	"sns-api/internal/social/internal/core/follow"
	"sns-api/internal/social/internal/core/media"
	"sns-api/internal/social/internal/core/post"
	"sns-api/internal/social/internal/core/review"
	"sns-api/internal/social/internal/core/user"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// AIConfig は、Claude の設定。APIKey が空なら AI は使わない
type AIConfig = claude.Config

// RecheckConfig は、判定せずに載せた投稿を判定し直す係の設定（day67 ステップ3）。Every が 0 なら回さない
type RecheckConfig = post.Recheck

// StorageConn は、ストレージへのつなぎ方（宛先・鍵・バケツ）
type StorageConn = s3.Config

// StorageConfig は、画像の置き場所（S3 互換。day55）。Endpoint が空なら画像は使わない
type StorageConfig struct {
	s3.Config
	MaxSize   int64
	TTL       time.Duration
	Setup     bool  // 起動の時にバケツ・CORS・期限の決まりを作る（手元だけ）
	MaxPixels int64 // 展開する前に寸法で縛る画素の数（ステップ3）。0 なら縛らない
	// どの投稿にも付いていない画像を、UnusedAfter より古ければ、SweepEvery ごとに消す（ステップ5）。SweepEvery が 0 なら回さない
	UnusedAfter, SweepEvery time.Duration
	// 読む URL の署名の時刻を丸める区切りと、その期限（ステップ6）
	URLWindow, URLTTL time.Duration
}

// Notifier は、データが変わった時に、BFF の作り置きを消す知らせの口
type Notifier interface {
	Invalidate(ctx context.Context, users, posts []string)
}

// EventsConfig は、知らせの流し方（day56 ステップ2）
type EventsConfig struct {
	Ping time.Duration // 黙っている接続に注釈を送る間隔。0 なら送らない
	// Redis は、台をまたいで知らせを配る置き場所（day56 ステップ4）。nil ならこの台の接続にだけ配る
	Redis *redis.Client
}

type Deps struct {
	Pool *pgxpool.Pool
	// ReadPool は、古くてもよい読み取りの接続（day58。replica）。nil なら Pool で読む
	ReadPool *pgxpool.Pool
	// ReadAfterWrite は、書いた人の読み取りを primary に戻すしかた（day58 ステップ3。"" | "sticky" | "lsn"）。StickyFor は sticky の長さ
	ReadAfterWrite string
	StickyFor      time.Duration
	// replica が落ちた・固まった・遅れた時に primary で読む（day58 ステップ5）。replica の1回の上限・失敗の後に使わない間・許す遅れ。0 で働かない
	ReadTimeout, ReadBreak, ReadMaxLag time.Duration
	Env                                httpenv.Env
	Notify                             Notifier
	AI                                 AIConfig
	Spec                               *openapi3.T // AI の答えの形（JSON Schema）を仕様から作る
	Storage                            StorageConfig
	Events                             EventsConfig
	// Keys は、投稿の本文・表示名・自己紹介を、利用者ごとの鍵で暗号化する（day60 ステップ3）。nil なら平文
	Keys    *datakey.Keyring
	Recheck RecheckConfig
	// AI のブレーカー（day67 ステップ4）。届かない失敗が BreakerFailures 回続いたら、BreakerOpen の間は呼ばない。BreakerOpen が 0 なら使わない
	BreakerFailures int
	BreakerOpen     time.Duration
}

// Module は、この機能の HTTP の口。AIEnabled は AI を使うか
type Module struct {
	*httpapi.FollowAPI // フォローと承認
	*httpapi.UserAPI   // 自分・プロフィール・部品としての利用者
	*httpapi.PostAPI   // 投稿・いいね・タイムライン・部品としての投稿
	*httpapi.AIAPI     // 判定・要約
	*httpapi.ReviewAPI // 人の確認（day67 ステップ5）
	*httpapi.MediaAPI  // 画像を置く（day55）
	*httpapi.EventsAPI // 自分宛ての知らせ（day56）
	AIEnabled          bool
	// CloseStreams は、止める時に長い接続（SSE）を閉じさせ、閉じた本数を返す（day59 ステップ2）
	CloseStreams func() int
	eraser       *erase.Service
}

// Erase は、退会した人の social の持ち物を消す（day60 ステップ2）。account の消す係が、users の行を消す前に呼ぶ。attempt はこれまでに試した回数
func (m *Module) Erase(ctx context.Context, userID uuid.UUID, name string, attempt int) error {
	return m.eraser.Erase(ctx, userID, name, attempt)
}

func New(d Deps) (*Module, error) {
	pool := d.Pool
	cl, err := claude.New(d.AI, d.Spec)
	if err != nil {
		return nil, err
	}
	followSvc := &follow.Service{Follows: &pg.Follow{Pool: pool, Keys: d.Keys}, Notify: d.Notify}
	userSvc := &user.Service{Users: &pg.User{Pool: pool, Keys: d.Keys}, Notify: d.Notify}
	// cl が nil の時は口を nil のままにする（nil の *Claude を入れると、nil でない口になる）
	aiSvc := &ai.Service{Posts: &pg.AIPosts{Pool: pool, Keys: d.Keys}}
	if d.BreakerFailures > 0 && d.BreakerOpen > 0 {
		aiSvc.Breaker = &ai.Breaker{Failures: d.BreakerFailures, Open: d.BreakerOpen, Now: time.Now}
	}
	if cl != nil {
		aiSvc.Moderator, aiSvc.Summarizer = cl, cl
	}
	// 知らせは、この台につながっている接続にだけ配る（day56 ステップ1）
	hub := live.NewHub()
	// 表に書いてから配る（day56 ステップ2）。張り直した接続には、Last-Event-ID の後の分を表から出し直す
	notices := &pg.Notices{Pool: pool}
	rec := &live.Recorder{Store: notices, Hub: hub}
	if d.Events.Redis != nil {
		rec.Bus = &live.Bus{Redis: d.Events.Redis, Hub: hub}
		go rec.Bus.Run(context.Background())
	}
	reads := &pg.Reads{Primary: pool, Replica: d.ReadPool, Mode: d.ReadAfterWrite, StickyFor: d.StickyFor,
		Timeout: d.ReadTimeout, Break: d.ReadBreak, MaxLag: d.ReadMaxLag}
	go reads.Watch(context.Background())
	posts := &pg.Post{Pool: pool, Reads: reads, Keys: d.Keys}
	postSvc := &post.Service{Posts: posts, Moderator: aiSvc, Notify: d.Notify, Events: rec, Rechecks: posts}
	if cl != nil && d.Recheck.Every > 0 {
		// api を何台並べても、行を SKIP LOCKED で借り合うので、同じ投稿を2台で判定しない（day67 ステップ3）
		go postSvc.RunRecheck(context.Background(), d.Recheck)
	}
	mediaAPI := &httpapi.MediaAPI{Env: d.Env}
	if sc := d.Storage; sc.Endpoint != "" {
		store := s3.New(sc.Config)
		if sc.Setup {
			setupStorage(store)
		}
		mediaAPI.Core = &media.Service{Storage: store, Uploads: &pg.Uploads{Pool: pool}, Processor: imaging.Processor{MaxPixels: sc.MaxPixels},
			MaxSize: sc.MaxSize, TTL: sc.TTL, Now: time.Now, UnusedAfter: sc.UnusedAfter,
			URLWindow: sc.URLWindow, URLTTL: sc.URLTTL}
		if sc.SweepEvery > 0 {
			// api を何台並べても、行を SKIP LOCKED で取り合い、ストレージの削除は冪等なので、二重に消しても壊れない
			go mediaAPI.Core.Run(context.Background(), sc.SweepEvery)
		}
	}
	postAPI := &httpapi.PostAPI{Core: postSvc, Env: d.Env}
	if mediaAPI.Core != nil { // nil の *media.Service を入れると、nil でない口になる
		postAPI.Media = mediaAPI.Core
	}
	eraser := &erase.Service{Store: &pg.Erase{Pool: pool}, Notify: d.Notify}
	if mediaAPI.Core != nil {
		eraser.Media = mediaAPI.Core
	}
	return &Module{
		eraser:       eraser,
		FollowAPI:    &httpapi.FollowAPI{Core: followSvc, Env: d.Env},
		UserAPI:      &httpapi.UserAPI{Core: userSvc, Env: d.Env},
		PostAPI:      postAPI,
		AIAPI:        &httpapi.AIAPI{Core: aiSvc, Env: d.Env},
		ReviewAPI:    &httpapi.ReviewAPI{Core: &review.Service{Store: &pg.Review{Pool: pool, Keys: d.Keys}, Notify: d.Notify, MaxAttempts: d.Recheck.Max}, Env: d.Env},
		MediaAPI:     mediaAPI,
		EventsAPI:    &httpapi.EventsAPI{Hub: hub, Backlog: notices, Env: d.Env, Ping: d.Events.Ping},
		AIEnabled:    cl != nil,
		CloseStreams: hub.Close,
	}, nil
}

// setupStorage は、ストレージが起き上がるまで数回やり直す（Compose では api と同時に起動するため）
func setupStorage(store *s3.Store) {
	for i := range 15 {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		err := store.Setup(ctx)
		cancel()
		if err == nil {
			slog.Info("storage ready")
			return
		}
		slog.Warn("storage setup", "try", i+1, "err", err)
		time.Sleep(time.Second)
	}
}
