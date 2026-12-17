// Package handler содержит HTTP-слой сервиса: роутер, хендлеры и middleware.
package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// NewRouter собирает роутер со всеми эндпоинтами API из спецификации.
// Пока хендлеры не реализованы, они отвечают 501 Not Implemented.
func NewRouter() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	r.Route("/api/user", func(r chi.Router) {
		r.Post("/register", notImplemented)
		r.Post("/login", notImplemented)

		r.Post("/orders", notImplemented)
		r.Get("/orders", notImplemented)

		r.Get("/balance", notImplemented)
		r.Post("/balance/withdraw", notImplemented)
		r.Get("/withdrawals", notImplemented)
	})

	return r
}

func notImplemented(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, http.StatusText(http.StatusNotImplemented), http.StatusNotImplemented)
}
