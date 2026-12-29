// Package handler содержит HTTP-слой сервиса: роутер и хендлеры.
package handler

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"

	"github.com/yukkat/benefit-service/internal/middleware"
)

// NewRouter собирает роутер со всеми эндпоинтами API из спецификации.
// jwtSecret — ключ, которым подписываются и проверяются токены.
// storage — хранилище, в работе это *repository.Storage.
func NewRouter(storage Storage, logger *slog.Logger, jwtSecret string) http.Handler {
	h := &Handler{storage: storage, logger: logger, jwtSecret: jwtSecret}

	r := chi.NewRouter()
	// Request ID берётся из заголовка X-Request-Id или создаётся новый.
	r.Use(chimw.RequestID)
	// Логируем запросы тем же slog-логгером, что и всё приложение.
	r.Use(middleware.Logger(logger))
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
