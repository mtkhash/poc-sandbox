package resetpw

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"arch/conformance"
)

// fake は、表の偽物。1行ずつ書き換えるだけで、決まりは持たない
type fake struct {
	mu      sync.Mutex
	rows    map[string]*conformance.State
	people  map[string]user
	byEmail map[string]string
	resets  map[string]*struct {
		userID  string
		expires time.Time
		used    bool
	}
	n int
}

func newFake() *fake {
	return &fake{rows: map[string]*conformance.State{}, people: map[string]user{}, byEmail: map[string]string{},
		resets: map[string]*struct {
			userID  string
			expires time.Time
			used    bool
		}{}}
}

func (f *fake) add(name, email string, keys int) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.n++
	id := string(rune('a' + f.n))
	f.rows[id] = &conformance.State{PasswordHash: "old-hash", ActiveAPIKeys: keys, ActiveRefresh: 1}
	f.people[id] = user{id, name, email}
	f.byEmail[email] = id
	return id
}

func (f *fake) userByEmail(_ context.Context, email string) (user, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id, ok := f.byEmail[email]
	if !ok {
		return user{}, errNotFound
	}
	return f.people[id], nil
}

func (f *fake) createReset(_ context.Context, h []byte, userID string, exp time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resets[string(h)] = &struct {
		userID  string
		expires time.Time
		used    bool
	}{userID: userID, expires: exp}
	return nil
}

func (f *fake) atomically(_ context.Context, fn func(tx) error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return fn(f)
}

func (f *fake) useReset(h []byte, now time.Time) (string, bool, error) {
	r := f.resets[string(h)]
	if r == nil || r.used || !now.Before(r.expires) {
		return "", false, nil
	}
	r.used = true
	return r.userID, true, nil
}
func (f *fake) setPassword(id, hash string) (user, error) {
	f.rows[id].PasswordHash = hash
	return f.people[id], nil
}
func (f *fake) bumpGeneration(id string) error            { f.rows[id].Generation++; return nil }
func (f *fake) expireOtherResets(string, time.Time) error { return nil }
func (f *fake) revokeRefreshTokens(id string, _ time.Time) error {
	f.rows[id].ActiveRefresh = 0
	return nil
}
func (f *fake) revokeAPIKeys(id string, _ time.Time) (int64, error) {
	n := int64(f.rows[id].ActiveAPIKeys)
	f.rows[id].ActiveAPIKeys = 0
	return n, nil
}

// post は、この切れは HTTP のハンドラーに決まりも入っているので、HTTP 経由で動かす（httptest）
func post(h http.Handler, path, ip string, body any) *httptest.ResponseRecorder {
	b, _ := json.Marshal(body)
	r := httptest.NewRequest("POST", path, bytes.NewReader(b))
	r.RemoteAddr = ip + ":5555"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestConformance(t *testing.T) {
	conformance.Run(t, func() *conformance.World {
		db, clock, pwned, mails := newFake(), conformance.NewClock(), &conformance.Pwned{}, &conformance.Mails{}
		f := &Feature{db: db, mail: mails, pwned: pwned, limiter: conformance.NewLimiter(3), clock: clock, appURL: conformance.AppURL,
			async: func(fn func()) { fn() }, hash: func(p string) (string, error) { return "h:" + p, nil }}
		mux := http.NewServeMux()
		f.Routes(mux)
		return &conformance.World{
			Request: func(_ context.Context, email, ip string) error {
				if w := post(mux, "/password-resets", ip, map[string]string{"email": email}); w.Code != 202 {
					t.Fatalf("status %d", w.Code)
				}
				return nil
			},
			Confirm: func(_ context.Context, tok, pw string) (conformance.Outcome, error) {
				switch w := post(mux, "/password-resets/confirm", "10.0.0.1", map[string]string{"token": tok, "password": pw}); w.Code {
				case 204:
					return conformance.OK, nil
				case 422:
					return conformance.Breached, nil
				default:
					return conformance.Invalid, nil
				}
			},
			AddUser: db.add,
			State:   func(id string) conformance.State { return *db.rows[id] },
			Clock:   clock, Pwned: pwned, Mails: mails,
		}
	})
}
