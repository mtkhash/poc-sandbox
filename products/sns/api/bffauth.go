package main

// 内部の API（BFF だけが呼ぶ "/" の下）に、「呼んでいるのは BFF だ」という証明を求める（day76 ステップ5）。
// 利用者の JWT だけでは、JWT を持つ誰でも BFF を飛ばして直に呼べた。/v1・/v2（API キー・OAuth）・OAuth の窓口・docs・/readyz は
// 外から呼ばれるのが正しいので、この守りの外（main.go で "/" の鎖にだけ付ける）。
// BFF_AUTH で選ぶ。空（既定）は今までどおり何もしない:
//   - token: X-Service-Token の JWT（HS256、鍵 SERVICE_TOKEN_KEY、sub=sns-web、aud=sns-api、寿命 60 秒以内）を確かめる
//   - mtls:  BFF_MTLS_ADDR の TLS の口で、BFF_MTLS_CA が発行したクライアント証明書（CN か SAN が sns-web）を確かめる。平文の口から来たら 401

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	bffSubject     = "sns-web"
	bffAudience    = "sns-api"
	bffTokenMaxAge = 60 * time.Second
)

// bffExempt は、BFF 以外が正当に叩く内部の道。IdP のサーバーが直に POST する Back-Channel Logout（day60 ステップ5）だけ。
// （/readyz は serve の mux で、OAuth の窓口・/v1・/v2・docs は root の別の口なので、もともとこの守りを通らない）
var bffExempt = []string{"POST /backchannel-logout"}

// requireBFF は、mode に応じて BFF の証明を確かめる。mode が空なら next をそのまま返す
func requireBFF(mode string, key []byte, next http.Handler) http.Handler {
	var check func(*http.Request) error
	switch mode {
	case "":
		return next
	case "token":
		check = func(r *http.Request) error {
			return checkServiceToken(r.Header.Get("X-Service-Token"), key, time.Now())
		}
	case "mtls":
		check = checkClientCert
	default:
		panic("BFF_AUTH は空・token・mtls のどれか: " + mode)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if slices.Contains(bffExempt, r.Method+" "+r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		if err := check(r); err != nil {
			slog.WarnContext(r.Context(), "BFF の証明がない", "mode", mode, "path", r.URL.Path, "err", err)
			writeProblem(w, http.StatusUnauthorized, "この API は BFF だけが呼べます", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// checkServiceToken は、BFF が要求ごとに作る短命の JWT を確かめる。利用者の JWT（Authorization）とは別の鍵・別のヘッダー
func checkServiceToken(raw string, key []byte, now time.Time) error {
	if raw == "" {
		return errors.New("X-Service-Token がない")
	}
	var c jwt.RegisteredClaims
	_, err := jwt.ParseWithClaims(raw, &c, func(*jwt.Token) (any, error) { return key, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithAudience(bffAudience), jwt.WithSubject(bffSubject),
		jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithTimeFunc(func() time.Time { return now }), jwt.WithLeeway(5*time.Second))
	if err != nil {
		return err
	}
	// 長い寿命のトークンを作られても受けない（漏れた1枚で長く通れないように）
	if c.IssuedAt == nil || c.ExpiresAt.Sub(c.IssuedAt.Time) > bffTokenMaxAge {
		return fmt.Errorf("寿命が %s を超える", bffTokenMaxAge)
	}
	return nil
}

// checkClientCert は、TLS の握手で確かめ済みの証明書の名前を見る。握手で CA の検証は済んでいるので、ここは「誰か」だけ
func checkClientCert(r *http.Request) error {
	if r.TLS == nil {
		return errors.New("TLS でない（平文の口）")
	}
	if len(r.TLS.VerifiedChains) == 0 || len(r.TLS.VerifiedChains[0]) == 0 {
		return errors.New("確かめたクライアント証明書がない")
	}
	leaf := r.TLS.VerifiedChains[0][0]
	if leaf.Subject.CommonName != bffSubject && !slices.Contains(leaf.DNSNames, bffSubject) {
		return fmt.Errorf("証明書の名前が %q", leaf.Subject.CommonName)
	}
	return nil
}

// startMTLS は、BFF_AUTH=mtls の時に、平文の口とは別に TLS の口を開く。クライアント証明書がなければ握手で断る
// （実験用: 止める時の後片付け〔day59〕は平文の口だけ）
func startMTLS(handler http.Handler) error {
	addr := os.Getenv("BFF_MTLS_ADDR")
	caPEM, err := os.ReadFile(os.Getenv("BFF_MTLS_CA"))
	if err != nil {
		return err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return errors.New("BFF_MTLS_CA に証明書がない")
	}
	cert, err := tls.LoadX509KeyPair(os.Getenv("BFF_MTLS_CERT"), os.Getenv("BFF_MTLS_KEY"))
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		TLSConfig: &tls.Config{
			Certificates: []tls.Certificate{cert},
			ClientCAs:    pool,
			ClientAuth:   tls.RequireAndVerifyClientCert,
			MinVersion:   tls.VersionTLS13,
		},
	}
	go func() {
		slog.Info("listening (mTLS)", "addr", addr)
		if err := srv.ListenAndServeTLS("", ""); err != nil {
			slog.Error("mTLS の口が止まりました", "err", err)
		}
	}()
	return nil
}
