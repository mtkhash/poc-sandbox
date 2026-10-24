// Package handler は、プレゼンテーション層。JSON を読み、service を呼び、状態コードに直す。
package handler

import (
	"encoding/json"
	"net/http"

	"arch/layered/service"
)

func New(s *service.Service, clientIP func(*http.Request) string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /password-resets", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Email string }
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		if err := s.Request(r.Context(), in.Email, clientIP(r)); err != nil {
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
		out, err := s.Confirm(r.Context(), in.Token, in.Password)
		switch {
		case err != nil:
			http.Error(w, "error", 500)
		case out == service.Invalid:
			http.Error(w, "invalid token", 400)
		case out == service.Breached:
			http.Error(w, "breached password", 422)
		default:
			w.WriteHeader(204)
		}
	})
	return mux
}
