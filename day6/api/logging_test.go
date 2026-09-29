package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// 既定のロガーをバッファに向け、テスト後に元に戻す。書かれたJSONを1行ずつ返す関数を返す
func captureLogs(t *testing.T) func() []map[string]any {
	t.Helper()
	var buf bytes.Buffer
	orig := slog.Default()
	slog.SetDefault(slog.New(contextHandler{slog.NewJSONHandler(&buf, nil)}))
	t.Cleanup(func() { slog.SetDefault(orig) })

	return func() []map[string]any {
		var lines []map[string]any
		dec := json.NewDecoder(&buf)
		for dec.More() {
			var m map[string]any
			if err := dec.Decode(&m); err != nil {
				t.Fatal(err)
			}
			lines = append(lines, m)
		}
		return lines
	}
}

// nginxから来たX-Request-IDが、原因のログとリクエストのログの両方に付き、5xxはERRORになること
func TestRequestLogOnServerError(t *testing.T) {
	logs := captureLogs(t)
	h := withRequestLog(withTimeout(newMux(hangingStore{}), 50*time.Millisecond))

	req := httptest.NewRequest("GET", "/api/links", nil)
	req.Header.Set("X-Request-ID", "from-nginx")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if got := rec.Header().Get("X-Request-ID"); got != "from-nginx" {
		t.Errorf("response X-Request-ID = %q, want %q", got, "from-nginx")
	}
	lines := logs()
	if len(lines) != 2 {
		t.Fatalf("got %d log lines, want 2 (cause + request): %v", len(lines), lines)
	}
	for _, l := range lines {
		if l["level"] != "ERROR" || l["request_id"] != "from-nginx" {
			t.Errorf("line = %v, want level=ERROR request_id=from-nginx", l)
		}
	}
	if last := lines[1]; last["msg"] != "request" || last["status"] != float64(500) {
		t.Errorf("request line = %v, want msg=request status=500", last)
	}
}

// 4xxは利用者側の誤りなのでINFO。X-Request-IDがなければ自分で発行する
func TestRequestLogOnNotFound(t *testing.T) {
	logs := captureLogs(t)
	rec := do(t, withRequestLog(newMux(NewMemoryStore())), "GET", "/nothing", "")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	lines := logs()
	if len(lines) != 1 {
		t.Fatalf("got %d log lines, want 1: %v", len(lines), lines)
	}
	l := lines[0]
	if l["level"] != "INFO" || l["status"] != float64(404) || l["path"] != "/nothing" {
		t.Errorf("line = %v, want level=INFO status=404 path=/nothing", l)
	}
	if id, _ := l["request_id"].(string); len(id) != 32 || id != rec.Header().Get("X-Request-ID") {
		t.Errorf("request_id = %q, want generated 32 hex chars matching the response header", id)
	}
}
