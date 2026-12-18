package main

// 実験用: Go の中で CPU・メモリをどこで使っているかを覗く口（day57 ステップ3）。
// LAB_PPROF=1 の時だけ、本来の口（:8080）とは別のリスナー（:6060）で net/http/pprof を開く。
// 関数の名前や、今どこで止まっているかが外に出るので、既定では開かない。DefaultServeMux は使わない（import するだけで生える口を本来のサーバーに混ぜない）

import (
	"log/slog"
	"net/http"
	"net/http/pprof"
	"os"
)

func startPprof() {
	if os.Getenv("LAB_PPROF") != "1" {
		return
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index) // heap・goroutine・allocs・mutex・block も、この下の名前で引ける
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile) // CPU（?seconds=N の間、1 秒に 100 回どこにいるかを数える）
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	slog.Warn("実験用の pprof が有効です", "addr", ":6060")
	go func() {
		if err := http.ListenAndServe(":6060", mux); err != nil {
			slog.Error("pprof が止まりました", "err", err)
		}
	}()
}
