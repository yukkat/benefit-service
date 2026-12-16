// Package app собирает зависимости сервиса и запускает его.
package app

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/yukkat/benefit-service/internal/handler"
)

// defaultRunAddress — временное значение до появления конфигурации (шаг 1).
const defaultRunAddress = ":8080"

// Run запускает HTTP-сервер и блокируется до его остановки.
func Run(logger *slog.Logger) error {
	srv := &http.Server{
		Addr:    defaultRunAddress,
		Handler: handler.NewRouter(),
	}

	logger.Info("starting gophermart", slog.String("address", srv.Addr))

	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
