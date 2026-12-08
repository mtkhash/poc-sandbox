package main

// フィーチャーフラグ（day74）。新旧2つの道をコードに入れておき、どちらを通るかを実行中に決める。
//   - FLAGD_HOST あり: OpenFeature の SDK で flagd（RPC）に聞く。利用者の ID を targetingKey に渡す（割合で出す時の、ハッシュの種。ステップ2）。
//     provider は判定を LRU に覚え、flagd から「定義が変わった」のストリームが届くと覚えを捨てる。プロセスはそのまま
//   - FLAGD_HOST なし: 全部のフラグがコードの既定値
//
// flagd に繋がらない・切れて猶予（FLAGD_RETRY_GRACE_PERIOD、既定 10 秒）が過ぎた・定義が消えた時も、SDK はコードの既定値を返す（ステップ5）。
// 片付けの順（ステップ6）: 100% にしたら既定値を新しい値に → v1 の道と判定を消して1台ずつ入れ替え → flags/flags.json から消す。tools/flags-audit.py で突き合わせる

import (
	"context"
	"log/slog"
	"net/http"
	"os"

	flagd "github.com/open-feature/go-sdk-contrib/providers/flagd/pkg"
	"github.com/open-feature/go-sdk/openfeature"
)

type flags struct {
	client *openfeature.Client // nil なら flagd なし（全部のフラグがコードの既定値）
}

func newFlags() *flags {
	if os.Getenv("FLAGD_HOST") == "" {
		slog.Info("flags", "source", "none")
		return &flags{}
	}
	// 設定（ホスト・ポート・覚え方・切れた時の猶予 FLAGD_RETRY_GRACE_PERIOD）は provider が FLAGD_* の環境変数から読む。RPC で聞く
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

// boolean は、その人に対するフラグの値と、判定の理由（day74 ステップ5）。
// flagd が落ちて猶予が過ぎた・定義が消えた時は、エラーを返さずコードの既定値 def になるので、理由（ERROR:FLAG_NOT_FOUND など）を見ないと気づけない。
// 新しいフラグは、名前と既定値を文字列の定数のまま直に書く（tools/flags-audit.py が呼び出しから名前と既定値を拾う）
func (f *flags) boolean(ctx context.Context, key string, def bool, userID string) (bool, string) {
	if f.client == nil {
		return def, "NO_PROVIDER"
	}
	d, err := f.client.BooleanValueDetails(ctx, key, def, openfeature.NewEvaluationContext(userID, nil))
	reason := string(d.Reason)
	if err != nil {
		reason += ":" + string(d.ErrorCode)
	}
	return d.Value, reason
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
