package resetpw

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
)

var errInvalid = errors.New("reset token invalid")

func (f *Feature) confirm(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in struct{ Token, Password string }
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		http.Error(w, "bad request", 400)
		return
	}
	if n, err := f.pwned.Count(ctx, in.Password); err != nil {
		slog.WarnContext(ctx, "pwned passwords unavailable", "err", err)
	} else if n > 0 {
		http.Error(w, "breached password", 422)
		return
	}
	hash, err := f.hash(in.Password)
	if err != nil {
		http.Error(w, "invalid token", 400)
		return
	}
	now := f.clock.Now()
	var u user
	var keys int64
	err = f.db.atomically(ctx, func(tx tx) error {
		id, ok, err := tx.useReset(hashToken(in.Token), now)
		if err != nil {
			return err
		}
		if !ok {
			return errInvalid
		}
		if u, err = tx.setPassword(id, hash); err != nil {
			return err
		}
		if err := tx.bumpGeneration(id); err != nil {
			return err
		}
		if err := tx.expireOtherResets(id, now); err != nil {
			return err
		}
		if err := tx.revokeRefreshTokens(id, now); err != nil {
			return err
		}
		keys, err = tx.revokeAPIKeys(id, now)
		return err
	})
	if errors.Is(err, errInvalid) {
		http.Error(w, "invalid token", 400)
		return
	}
	if err != nil {
		http.Error(w, "error", 500)
		return
	}
	body := "パスワードのリセットで、パスワードが変わりました。ほかの端末のログインは止めました。\n"
	if keys > 0 {
		body += fmt.Sprintf("API キー %d 個も止めました。\n", keys)
	}
	f.send(u.email, "パスワードが変わりました", body)
	w.WriteHeader(204)
}
