// Package httpapi は、HTTP のアダプター。JSON を読み、core を呼び、状態コードに直す
package httpapi

import (
	"encoding/json"
	"net/http"

	"arch/hexagonal/core"
)

func New(c *core.Core, clientIP func(*http.Request) string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /password-resets", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Email string }
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		if err := c.RequestReset(r.Context(), in.Email, clientIP(r)); err != nil {
			http.Error(w, "error", 500)
			return
		}
		w.WriteHeader(202)
	})
	mux.HandleFunc("POST /password-resets/confirm", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Token, Password string }
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		out, err := c.ConfirmReset(r.Context(), in.Token, in.Password)
		switch {
		case err != nil:
			http.Error(w, "error", 500)
		case out == core.Invalid:
			http.Error(w, "invalid token", 400)
		case out == core.Breached:
			http.Error(w, "breached password", 422)
		default:
			w.WriteHeader(204)
		}
	})
	return mux
}
