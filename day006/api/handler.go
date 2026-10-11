package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"time"
)

const (
	codeLength   = 6
	maxURLLength = 2048
	// 衝突（同じコードが既にある）時に作り直す上限。62^6通りあるので実際にはほぼ1回で決まる
	maxCodeAttempts = 5
	// 有効期限の上限（day11）。数十秒〜数分で切れるテストデータを作れるよう、下限は1秒にする
	maxExpiresIn = 365 * 24 * time.Hour
)

// 英数字62種（crypto/randのrand.Textは大文字+数字のbase32で26文字固定なので使わない）
const codeAlphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

func generateCode() string {
	b := make([]byte, codeLength)
	for i := range b {
		b[i] = codeAlphabet[randIndex(len(codeAlphabet))]
	}
	return string(b)
}

// 0〜n-1の一様な乱数。byte(0〜255)をそのまま % n すると先頭の文字が出やすくなる（偏り）ので、
// nの倍数に収まらない値は捨てて引き直す
func randIndex(n int) int {
	limit := 256 - 256%n
	var buf [1]byte
	for {
		rand.Read(buf[:]) // Go 1.24以降、crypto/randのReadはエラーを返さない（失敗時はプロセスを落とす）
		if int(buf[0]) < limit {
			return int(buf[0]) % n
		}
	}
}

// http/httpsの絶対URLだけ受け付ける（javascript: などをリダイレクト先にされないように）
func validateURL(raw string) error {
	if raw == "" {
		return errors.New("url を指定してください")
	}
	if len(raw) > maxURLLength {
		return fmt.Errorf("url は%dバイト以内にしてください", maxURLLength)
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("http:// または https:// で始まるURLを指定してください")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	// ヘッダー送信後なのでステータスは変えられない。失敗（クライアント切断など）はログに残す
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("レスポンスの書き込みに失敗しました", "err", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// 短縮コードの衝突が maxCodeAttempts 回続いた
var errCodeExhausted = errors.New("短縮コードの衝突が続きました")

type server struct {
	store Store
}

// 有効期限の秒数を期限の時刻にする。nilなら無期限
func expiresAtFrom(seconds *int64, now time.Time) (*time.Time, error) {
	if seconds == nil {
		return nil, nil
	}
	if *seconds < 1 || *seconds > int64(maxExpiresIn/time.Second) {
		return nil, fmt.Errorf("expiresInSeconds は1〜%dの整数にしてください", int64(maxExpiresIn/time.Second))
	}
	t := now.Add(time.Duration(*seconds) * time.Second).UTC()
	return &t, nil
}

// POST /api/links {"url": "...", "expiresInSeconds": 60} → 発行したLink。
// expiresInSeconds は省略可（省略すると無期限）
func (s *server) handleCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL              string `json:"url"`
		ExpiresInSeconds *int64 `json:"expiresInSeconds"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "JSONの形式が正しくありません")
		return
	}
	if err := validateURL(req.URL); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	// 期限はAPIの時計で決め、判定（Resolve・バッチ）はDBの時計で行う。
	// 同じホストのコンテナなら時計は同じだが、別のマシンに分かれると時計のずれの分だけ前後する
	expiresAt, err := expiresAtFrom(req.ExpiresInSeconds, time.Now())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	for range maxCodeAttempts {
		link, err := s.store.Create(r.Context(), generateCode(), req.URL, expiresAt)
		if errors.Is(err, ErrCodeDuplicate) {
			continue
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "短縮URLの作成に失敗しました", "err", err)
			writeError(w, http.StatusInternalServerError, "短縮URLの作成に失敗しました")
			return
		}
		writeJSON(w, http.StatusCreated, link)
		return
	}
	// "err" を付けると、Sentryにも送られる（day12。sentry.go の sentryErrorHandler は "err" のあるERRORだけを送る）
	slog.ErrorContext(r.Context(), "短縮コードの衝突が続いたため作成を諦めました", "err", errCodeExhausted, "attempts", maxCodeAttempts)
	writeError(w, http.StatusInternalServerError, "短縮URLの作成に失敗しました")
}

// GET /api/links → Linkの配列（新しい順）
func (s *server) handleList(w http.ResponseWriter, r *http.Request) {
	links, err := s.store.List(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "一覧の取得に失敗しました", "err", err)
		writeError(w, http.StatusInternalServerError, "一覧の取得に失敗しました")
		return
	}
	writeJSON(w, http.StatusOK, links)
}

// DELETE /api/links/{code}
func (s *server) handleDelete(w http.ResponseWriter, r *http.Request) {
	err := s.store.Delete(r.Context(), r.PathValue("code"))
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusNotFound, "短縮URLが見つかりません")
		return
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "削除に失敗しました", "err", err)
		writeError(w, http.StatusInternalServerError, "削除に失敗しました")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GET /{code} → 元のURLへ302リダイレクト。期限切れも404（バッチが消した後と同じ結果にする）
func (s *server) handleRedirect(w http.ResponseWriter, r *http.Request) {
	target, err := s.store.Resolve(r.Context(), r.PathValue("code"))
	if errors.Is(err, ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "リダイレクト先の取得に失敗しました", "err", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	// 301はブラウザにキャッシュされ、2回目以降サーバーに来なくなる（クリック数を数えられない）ので302
	http.Redirect(w, r, target, http.StatusFound)
}

func (s *server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// リクエストのcontextに期限を付ける。pgxはcontextの期限を守るので、DBが応答しない（固まっている）時も
// 待ち続けずにエラーを返せる（期限なしだと、クライアントかnginxが諦めるまで待たされる。ステップ5で再現）
func withTimeout(next http.Handler, d time.Duration) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), d)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// ルーティングを組み立てる。テストからもサーバーを起動せずに呼べるよう main から分けている
func newMux(store Store) *http.ServeMux {
	s := &server{store: store}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/links", withRoute(s.handleCreate))
	mux.HandleFunc("GET /api/links", withRoute(s.handleList))
	mux.HandleFunc("DELETE /api/links/{code}", withRoute(s.handleDelete))
	mux.HandleFunc("GET /healthz", withRoute(s.handleHealth))
	// より具体的なパターン（/healthz など）が優先されるので、残りの1階層パスだけがここに来る
	mux.HandleFunc("GET /{code}", withRoute(s.handleRedirect))
	// day12: Sentryに届くかを確かめるための、わざとpanic・エラーを起こすルート。SENTRY_TEST_ROUTES=true の時だけ
	if os.Getenv("SENTRY_TEST_ROUTES") == "true" {
		mux.HandleFunc("GET /api/sentry-test/panic", withRoute(handleSentryTestPanic))
		mux.HandleFunc("GET /api/sentry-test/error", withRoute(handleSentryTestError))
	}
	return mux
}

// panicはsentryhttp（withSentry）が拾ってSentryに送り、net/httpが接続を切る（クライアントには応答が返らない）
func handleSentryTestPanic(http.ResponseWriter, *http.Request) {
	panic("Sentryテスト: APIのpanic")
}

var errSentryTest = errors.New("テスト用の元のエラー")

// ERRORのログ（"err" 付き）がIssueになるかを見る。%w で包んだエラーは、Sentryで元のエラーと2段に分かれて表示される
func handleSentryTestError(w http.ResponseWriter, r *http.Request) {
	err := fmt.Errorf("わざと起こしたAPIのエラー（Sentryテスト）: %w", errSentryTest)
	slog.ErrorContext(r.Context(), "Sentryテストのエラーです", "err", err)
	writeError(w, http.StatusInternalServerError, "Sentryテストのエラーです")
}
