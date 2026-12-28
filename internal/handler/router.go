// Package handler содержит HTTP-слой сервиса: роутер и хендлеры.
package handler

import (
	"database/sql"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"

	"github.com/yukkat/benefit-service/internal/middleware"
)

// NewRouter собирает роутер со всеми эндпоинтами API из спецификации.
// jwtSecret — ключ, которым подписываются и проверяются токены.
func NewRouter(db *sql.DB, logger *slog.Logger, jwtSecret string) http.Handler {
	h := &Handler{db: db, logger: logger, jwtSecret: jwtSecret}

	r := chi.NewRouter()
	r.Use(chimw.Logger)
	r.Use(chimw.Recoverer)
	// Сжимаем ответы, если клиент прислал Accept-Encoding: gzip.
	r.Use(middleware.Compress)
	// Распаковываем запросы с Content-Encoding: gzip.
	r.Use(middleware.Decompress)

	r.Route("/api/user", func(r chi.Router) {
		// Регистрация и вход доступны без токена.
		r.Post("/register", h.Register)
		r.Post("/login", h.Login)

		// Остальные ручки — только с токеном.
		r.Group(func(r chi.Router) {
			r.Use(middleware.Auth(jwtSecret))

			r.Post("/orders", h.UploadOrder)
			r.Get("/orders", h.GetOrders)

			r.Get("/balance", h.GetBalance)
			r.Post("/balance/withdraw", h.Withdraw)
			r.Get("/withdrawals", h.GetWithdrawals)
		})
	})

	return r
}
