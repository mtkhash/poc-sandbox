package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func do(t *testing.T, mux http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func createLink(t *testing.T, mux http.Handler, url string) Link {
	t.Helper()
	rec := do(t, mux, "POST", "/api/links", `{"url":"`+url+`"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body: %s)", rec.Code, rec.Body)
	}
	var l Link
	if err := json.NewDecoder(rec.Body).Decode(&l); err != nil {
		t.Fatal(err)
	}
	return l
}

func TestCreateAndRedirect(t *testing.T) {
	mux := newMux(NewMemoryStore())
	l := createLink(t, mux, "https://example.com/very/long/path?q=1")

	if len(l.Code) != codeLength {
		t.Errorf("code = %q, want length %d", l.Code, codeLength)
	}

	rec := do(t, mux, "GET", "/"+l.Code, "")
	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302", rec.Code)
	}
	if got := rec.Header().Get("Location"); got != l.URL {
		t.Errorf("Location = %q, want %q", got, l.URL)
	}
}

func TestClicksAreCounted(t *testing.T) {
	mux := newMux(NewMemoryStore())
	l := createLink(t, mux, "https://example.com")
	for range 3 {
		do(t, mux, "GET", "/"+l.Code, "")
	}

	var links []Link
	if err := json.NewDecoder(do(t, mux, "GET", "/api/links", "").Body).Decode(&links); err != nil {
		t.Fatal(err)
	}
	if len(links) != 1 || links[0].Clicks != 3 {
		t.Errorf("links = %+v, want 1 link with 3 clicks", links)
	}
}

func TestListIsNewestFirst(t *testing.T) {
	mux := newMux(NewMemoryStore())
	first := createLink(t, mux, "https://example.com/1")
	second := createLink(t, mux, "https://example.com/2")

	var links []Link
	if err := json.NewDecoder(do(t, mux, "GET", "/api/links", "").Body).Decode(&links); err != nil {
		t.Fatal(err)
	}
	if len(links) != 2 || links[0].Code != second.Code || links[1].Code != first.Code {
		t.Errorf("links = %+v, want [second, first]", links)
	}
}

func TestDelete(t *testing.T) {
	mux := newMux(NewMemoryStore())
	l := createLink(t, mux, "https://example.com")

	if rec := do(t, mux, "DELETE", "/api/links/"+l.Code, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want 204", rec.Code)
	}
	if rec := do(t, mux, "GET", "/"+l.Code, ""); rec.Code != http.StatusNotFound {
		t.Errorf("redirect after delete status = %d, want 404", rec.Code)
	}
	if rec := do(t, mux, "DELETE", "/api/links/"+l.Code, ""); rec.Code != http.StatusNotFound {
		t.Errorf("second delete status = %d, want 404", rec.Code)
	}
}

func TestCreateRejectsInvalidInput(t *testing.T) {
	mux := newMux(NewMemoryStore())
	tests := map[string]string{
		"not json":   `hello`,
		"empty":      `{"url":""}`,
		"no scheme":  `{"url":"example.com"}`,
		"javascript": `{"url":"javascript:alert(1)"}`,
		"ftp":        `{"url":"ftp://example.com"}`,
		"too long":   `{"url":"https://example.com/` + strings.Repeat("a", maxURLLength) + `"}`,
		"no host":    `{"url":"https://"}`,
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			if rec := do(t, mux, "POST", "/api/links", body); rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400 (body: %s)", rec.Code, rec.Body)
			}
		})
	}
}

func TestCreateWithExpiry(t *testing.T) {
	mux := newMux(NewMemoryStore())
	before := time.Now()
	rec := do(t, mux, "POST", "/api/links", `{"url":"https://example.com","expiresInSeconds":60}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body: %s)", rec.Code, rec.Body)
	}
	var l Link
	if err := json.NewDecoder(rec.Body).Decode(&l); err != nil {
		t.Fatal(err)
	}
	if l.ExpiresAt == nil || l.ExpiresAt.Before(before.Add(60*time.Second)) || l.ExpiresAt.After(time.Now().Add(60*time.Second)) {
		t.Errorf("expiresAt = %v, want about 60s later", l.ExpiresAt)
	}
	if rec := do(t, mux, "GET", "/"+l.Code, ""); rec.Code != http.StatusFound {
		t.Errorf("redirect status = %d, want 302 before expiry", rec.Code)
	}

	// 省略すると無期限（JSONでは null）
	rec = do(t, mux, "POST", "/api/links", `{"url":"https://example.com"}`)
	if !strings.Contains(rec.Body.String(), `"expiresAt":null`) {
		t.Errorf("body = %s, want expiresAt null", rec.Body)
	}
}

func TestExpiredLinkIs404(t *testing.T) {
	store := NewMemoryStore()
	past := time.Now().Add(-time.Second)
	if _, err := store.Create(context.Background(), "old", "https://example.com", &past); err != nil {
		t.Fatal(err)
	}
	if rec := do(t, newMux(store), "GET", "/old", ""); rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestCreateRejectsInvalidExpiry(t *testing.T) {
	mux := newMux(NewMemoryStore())
	for _, v := range []string{"0", "-1", "31536001", "1.5", `"60"`} {
		t.Run(v, func(t *testing.T) {
			body := `{"url":"https://example.com","expiresInSeconds":` + v + `}`
			if rec := do(t, mux, "POST", "/api/links", body); rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400 (body: %s)", rec.Code, rec.Body)
			}
		})
	}
}

func TestUnknownCodeIs404(t *testing.T) {
	mux := newMux(NewMemoryStore())
	if rec := do(t, mux, "GET", "/nothing", ""); rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestHealth(t *testing.T) {
	mux := newMux(NewMemoryStore())
	if rec := do(t, mux, "GET", "/healthz", ""); rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
}

// 乱数の偏りがないか大まかに確認する（62文字すべてが出現すること）
func TestGenerateCodeUsesWholeAlphabet(t *testing.T) {
	seen := map[rune]bool{}
	for range 2000 {
		for _, c := range generateCode() {
			seen[c] = true
		}
	}
	if len(seen) != len(codeAlphabet) {
		t.Errorf("saw %d distinct chars, want %d", len(seen), len(codeAlphabet))
	}
}

// DBが応答しない状態を模したStore。contextが打ち切られるまで戻らない
type hangingStore struct{ Store }

func (hangingStore) List(ctx context.Context) ([]Link, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestTimeoutWhenStoreHangs(t *testing.T) {
	h := withTimeout(newMux(hangingStore{}), 50*time.Millisecond)

	start := time.Now()
	rec := do(t, h, "GET", "/api/links", "")
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("took %v, want to give up around 50ms", elapsed)
	}
}
