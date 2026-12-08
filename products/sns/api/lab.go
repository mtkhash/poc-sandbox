package main

// 画面の形にせず、部品ごとに返す API（ステップ4）。BFF が組み立てる形と、Go が JOIN でまとめて返す形（/timeline）を比べる

import (
	"log/slog"
	// LAB_FAIL_RATE の 503 のくじだけに使う（秘密・トークンには使わない。day74 ステップ4）
	"math/rand/v2" // nosemgrep: go.lang.security.audit.crypto.math_random.math-random-used
	"net/http"
	"os"
	"strings"
	"time"
)

// ---- ハンドラー ----

// ---- 実験用: わざと遅くする・失敗させる ----

// labFaults は、Go と BFF の間が遠い・Go の一部が遅い・落ちた、を手元で再現する（ステップ4）。
// LAB_DELAY=20ms … 全部のリクエストを待たせる（往復の遅れの代わり）
// LAB_SLOW_PATH=/users/alice/posts LAB_SLOW=2s … そのパスで始まるものだけ、さらに待たせる
// LAB_FAIL_PATH=/parts/likes … そのパスで始まるものを 503 にする
// LAB_FAIL_RATE=0.005 … 各リクエストをこの確率で 503 にする（ふだんの 5xx の代わり。day74 ステップ4）
// LAB_LOG=1 … 届いたリクエストを1行ずつログに出す（BFF が Go を何回呼んだかを数える。ステップ5）
func labFaults(next http.Handler) http.Handler {
	delay := durationEnv("LAB_DELAY", 0)
	slowPath, slow := os.Getenv("LAB_SLOW_PATH"), durationEnv("LAB_SLOW", 0)
	failPath := os.Getenv("LAB_FAIL_PATH")
	logAll := os.Getenv("LAB_LOG") == "1"
	failRate := floatEnv("LAB_FAIL_RATE", 0)
	if delay == 0 && slowPath == "" && failPath == "" && !logAll && failRate == 0 {
		return next
	}
	slog.Warn("実験用の遅れ・失敗・ログが有効です", "delay", delay, "slowPath", slowPath, "slow", slow, "failPath", failPath, "log", logAll, "failRate", failRate)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if logAll {
			slog.Info("req", "method", r.Method, "path", r.URL.Path, "auth", r.Header.Get("Authorization") != "")
		}
		d := delay
		if slowPath != "" && strings.HasPrefix(r.URL.Path, slowPath) {
			d += slow
		}
		if d > 0 {
			select {
			case <-time.After(d):
			case <-r.Context().Done():
				return
			}
		}
		if (failPath != "" && strings.HasPrefix(r.URL.Path, failPath)) || (failRate > 0 && rand.Float64() < failRate) {
			writeProblem(w, http.StatusServiceUnavailable, "", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}
