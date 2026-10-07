package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// PNGファイルの先頭8バイト（シグネチャ）
var pngSignature = []byte("\x89PNG\r\n\x1a\n")

func TestQR(t *testing.T) {
	tests := []struct {
		name        string
		text        string
		wantStatus  int
		wantPNG     bool
		wantErrText string
	}{
		{name: "英数字", text: "hello", wantStatus: http.StatusOK, wantPNG: true},
		{name: "日本語", text: "こんにちは", wantStatus: http.StatusOK, wantPNG: true},
		{name: "上限ちょうど（日本語500文字）", text: strings.Repeat("あ", 500), wantStatus: http.StatusOK, wantPNG: true},
		{name: "textなし", text: "", wantStatus: http.StatusBadRequest, wantErrText: "text パラメータを指定してください"},
		{name: "上限超え", text: strings.Repeat("a", 501), wantStatus: http.StatusBadRequest, wantErrText: "500文字以内"},
	}

	mux := newMux()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/qr?text="+url.QueryEscape(tt.text), nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if tt.wantPNG {
				if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
					t.Errorf("Content-Type = %q, want image/png", ct)
				}
				if !bytes.HasPrefix(rec.Body.Bytes(), pngSignature) {
					t.Error("レスポンスがPNGではない")
				}
			}
			if tt.wantErrText != "" && !strings.Contains(rec.Body.String(), tt.wantErrText) {
				t.Errorf("body = %s, want to contain %q", rec.Body.String(), tt.wantErrText)
			}
		})
	}
}

func TestQRMethodNotAllowed(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/qr?text=hello", nil)
	rec := httptest.NewRecorder()
	newMux().ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

func TestIndex(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	newMux().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), "QRコード生成") {
		t.Error("埋め込んだindex.htmlが返っていない")
	}
}
