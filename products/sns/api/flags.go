package main

// フィーチャーフラグ（day74 ステップ1）。新旧2つの道をコードに入れておき、どちらを通るかを実行中に決める。
// 置き場所は2つ:
//   - FLAGD_HOST あり: OpenFeature の SDK で flagd（RPC）に聞く。利用者の ID を targetingKey に渡す（割合で出す時の、ハッシュの種。ステップ2）。
//     provider は判定を LRU に覚え、flagd から「定義が変わった」のストリームが届くと覚えを捨てる。プロセスはそのまま
//   - FLAGD_HOST なし: 環境変数 TIMELINE_V2=1 で全員 on。起動の時に1回だけ読むので、変えるには作り直す（A の方式）
//
// 既定は off（今までの動き）。flagd に繋がらない・まだ準備ができていない時も、SDK が既定値 off を返す

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	flagd "github.com/open-feature/go-sdk-contrib/providers/flagd/pkg"
	"github.com/open-feature/go-sdk/openfeature"
)

type flags struct {
	client     *openfeature.Client // nil なら環境変数
	timelineV2 bool                // 環境変数の時の値
	// v2 の道で使うフォローの数（day74 ステップ4）。social の接続で数える
	following func(ctx context.Context, id uuid.UUID) (int, error)
	// 実験用の仕込み（day74 ステップ4）。LAB_V2_BUG=1 の時だけ、v2 の道が「フォローが0人」の人で 500 を返す（空の一覧を扱い忘れた形）
	v2Bug bool
	// カナリアの台か（day74 ステップ4）。APP_VERSION=canary の台は、フラグに関わらず v2 の道を通る（新しい版に新しい道が入っている形）
	canary bool
}

// followingCounter は、承認済みのフォローの数を数える（day74 ステップ4）
func followingCounter(db *pgxpool.Pool) func(context.Context, uuid.UUID) (int, error) {
	return func(ctx context.Context, id uuid.UUID) (n int, err error) {
		err = db.QueryRow(ctx, `SELECT count(*) FROM follows WHERE follower_id = $1 AND status = 'accepted'`, id).Scan(&n)
		return n, err
	}
}

func newFlags(db *pgxpool.Pool) *flags {
	f := newFlagSource()
	f.following = followingCounter(db)
	f.v2Bug = os.Getenv("LAB_V2_BUG") == "1"
	f.canary = os.Getenv("APP_VERSION") == "canary"
	if f.v2Bug {
		slog.Warn("実験用: v2 の道はフォローが0人の人で 500 を返します（LAB_V2_BUG）", "canary", f.canary)
	}
	return f
}

func newFlagSource() *flags {
	if os.Getenv("FLAGD_HOST") == "" {
		f := &flags{timelineV2: os.Getenv("TIMELINE_V2") == "1"}
		slog.Info("flags", "source", "env", "timeline_v2", f.timelineV2)
		return f
	}
	// 設定（ホスト・ポート・覚え方）は provider が FLAGD_* の環境変数から読む。RPC で聞く
	p, err := flagd.NewProvider(flagd.WithRPCResolver())
	if err != nil {
		slog.Error("flagd の provider を作れません。フラグは既定値で動きます", "err", err)
		return &flags{}
	}
	// 待たずに設定する。flagd が落ちていても api は起動し、準備ができるまでは既定値を返す
	if err := openfeature.SetProvider(p); err != nil {
		slog.Error("flagd の provider を設定できません", "err", err)
	}
	slog.Info("flags", "source", "flagd", "host", os.Getenv("FLAGD_HOST"))
	return &flags{client: openfeature.NewDefaultClient()}
}

// timelineV2On は、その人に新しいタイムラインを出すか。2つ目は判定の理由（day74 ステップ5）。
// flagd が落ちた・フラグが消えた時は、エラーを返さずコードの既定値 false（v1）になるので、理由（ERROR:FLAG_NOT_FOUND など）を見ないと気づけない
func (f *flags) timelineV2On(ctx context.Context, userID string) (bool, string) {
	if f.client == nil {
		return f.timelineV2, "ENV"
	}
	d, err := f.client.BooleanValueDetails(ctx, "timeline_v2", false, openfeature.NewEvaluationContext(userID, nil))
	reason := string(d.Reason)
	if err != nil {
		reason += ":" + string(d.ErrorCode)
	}
	return d.Value, reason
}

// withTimelineFlag は、GET /timeline の時だけ判定し、結果を応答のヘッダー X-Timeline-Variant（v1・v2）に書く。
// v2 の道（day74 ステップ4）は、フォローの数を数えて X-Timeline-Following に書く（フォローが少ない人に「おすすめ」を出す下準備、という想定の小さな違い。
// 本文・OpenAPI は変えない）。identify の内側に置くので、ログインしている人の ID が使える
func withTimelineFlag(f *flags, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/timeline" {
			if p, ok := principalFrom(r.Context()); ok {
				start := time.Now()
				v := "v1"
				on, reason := f.timelineV2On(r.Context(), p.id.String())
				if f.canary || on {
					v = "v2"
				}
				w.Header().Set("X-Timeline-Variant", v)
				w.Header().Set("X-Flag-Reason", reason) // 判定の理由（day74 ステップ5）
				w.Header().Set("X-Flag-Eval-Us", strconv.FormatInt(time.Since(start).Microseconds(), 10)) // 判定1回の手間（計測用）
				if v == "v2" && f.following != nil {
					n, err := f.following(r.Context(), p.id)
					if err != nil {
						writeProblem(w, http.StatusInternalServerError, "", nil)
						return
					}
					// 仕込んだ不具合（day74 ステップ4）: 0人の時を扱い忘れ、500 になる
					if n == 0 && f.v2Bug {
						slog.Error("timeline v2: フォローが0人", "user", p.id)
						writeProblem(w, http.StatusInternalServerError, "", nil)
						return
					}
					w.Header().Set("X-Timeline-Following", strconv.Itoa(n))
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// withInstance は、全部の応答に X-Instance（どの台が答えたか）と X-Version（版の名前。day74 ステップ3。カナリアの台だけ別の値にする。空なら付けない）を付ける。
// labFaults の外側に置き、実験用の 503 にも付くようにする（版ごとに 5xx を数えるため。day74 ステップ4）
func withInstance(next http.Handler) http.Handler {
	host, _ := os.Hostname()
	version := os.Getenv("APP_VERSION")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Instance", host)
		if version != "" {
			w.Header().Set("X-Version", version)
		}
		next.ServeHTTP(w, r)
	})
}
