package resetpw

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
)

var errNotFound = errors.New("not found")

func (f *Feature) request(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in struct{ Email string }
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		http.Error(w, "bad request", 400)
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	ok, err := f.limiter.Allow(ctx, email, ip)
	if err != nil {
		http.Error(w, "error", 500)
		return
	}
	if !ok {
		w.WriteHeader(202)
		return
	}
	u, err := f.db.userByEmail(ctx, email)
	if errors.Is(err, errNotFound) {
		w.WriteHeader(202) // いない人にも同じ応答
		return
	}
	if err != nil {
		http.Error(w, "error", 500)
		return
	}
	token, hash := newToken()
	if err := f.db.createReset(ctx, hash, u.id, f.clock.Now().Add(ttl)); err != nil {
		http.Error(w, "error", 500)
		return
	}
	link := f.appURL + "/reset/confirm#token=" + token
	f.send(email, "パスワードのリセット", fmt.Sprintf("@%s のパスワードを替えるには、30分以内に次のリンクを開いてください（1回だけ使えます）。\n\n%s\n", u.name, link))
	w.WriteHeader(202)
}

func (f *Feature) send(to, subject, body string) {
	f.async(func() {
		if err := f.mail.Send(to, subject, body); err != nil {
			slog.Error("mail", "err", err)
		}
	})
}

func newToken() (string, []byte) {
	b := make([]byte, 32)
	rand.Read(b)
	t := base64.RawURLEncoding.EncodeToString(b)
	return t, hashToken(t)
}

func hashToken(t string) []byte {
	h := sha256.Sum256([]byte(t))
	return h[:]
}
