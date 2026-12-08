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

	flagd "github.com/open-feature/go-sdk-contrib/providers/flagd/pkg"
	"github.com/open-feature/go-sdk/openfeature"
)

type flags struct {
	client     *openfeature.Client // nil なら環境変数
	timelineV2 bool                // 環境変数の時の値
}

func newFlags() *flags {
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

// timelineV2On は、その人に新しいタイムラインを出すか
func (f *flags) timelineV2On(ctx context.Context, userID string) bool {
	if f.client == nil {
		return f.timelineV2
	}
	on, _ := f.client.BooleanValue(ctx, "timeline_v2", false, openfeature.NewEvaluationContext(userID, nil))
	return on
}

// withTimelineFlag は、GET /timeline の時だけ判定し、結果を応答のヘッダー X-Timeline-Variant（v1・v2）に書く。
// 中身はまだ変えない（ステップ4で v2 の道を足す）。identify の内側に置くので、ログインしている人の ID が使える
func withTimelineFlag(f *flags, next http.Handler) http.Handler {
	host, _ := os.Hostname()
	version := os.Getenv("APP_VERSION") // 版の名前（day74 ステップ3。カナリアの台だけ別の値にする）。空なら付けない
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Instance", host) // どの台が答えたか
		if version != "" {
			w.Header().Set("X-Version", version)
		}
		if r.Method == http.MethodGet && r.URL.Path == "/timeline" {
			if p, ok := principalFrom(r.Context()); ok {
				start := time.Now()
				v := "v1"
				if f.timelineV2On(r.Context(), p.id.String()) {
					v = "v2"
				}
				w.Header().Set("X-Timeline-Variant", v)
				w.Header().Set("X-Flag-Eval-Us", strconv.FormatInt(time.Since(start).Microseconds(), 10)) // 判定1回の手間（計測用）
			}
		}
		next.ServeHTTP(w, r)
	})
}
