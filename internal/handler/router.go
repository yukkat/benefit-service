// Package handler содержит HTTP-слой сервиса: роутер, хендлеры и middleware.
package handler

import (
	"database/sql"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// NewRouter собирает роутер со всеми эндпоинтами API из спецификации.
// Ещё не реализованные хендлеры отвечают 501 Not Implemented.
func NewRouter(db *sql.DB, logger *slog.Logger) http.Handler {
	h := &Handler{db: db, logger: logger}

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	r.Route("/api/user", func(r chi.Router) {
		// Регистрация и вход доступны без токена.
		r.Post("/register", h.Register)
		r.Post("/login", h.Login)

		// Остальные ручки — только с токеном.
		r.Group(func(r chi.Router) {
			r.Use(Auth)

			r.Post("/orders", notImplemented)
			r.Get("/orders", notImplemented)

			r.Get("/balance", notImplemented)
			r.Post("/balance/withdraw", notImplemented)
			r.Get("/withdrawals", notImplemented)
		})
	})

	return r
}

func notImplemented(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, http.StatusText(http.StatusNotImplemented), http.StatusNotImplemented)
}
