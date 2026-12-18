// Package app собирает зависимости сервиса и запускает его.
package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/yukkat/benefit-service/internal/config"
	"github.com/yukkat/benefit-service/internal/handler"
	"github.com/yukkat/benefit-service/internal/repository"
)

// shutdownTimeout — сколько ждём завершения текущих запросов при остановке.
const shutdownTimeout = 5 * time.Second

// Run запускает сервис и блокируется до его остановки (Ctrl+C или SIGTERM).
func Run(logger *slog.Logger) error {
	cfg := config.Load()

	if cfg.DatabaseURI == "" {
		return errors.New("database URI is not set: use -d flag or DATABASE_URI")
	}

	// ctx отменится, когда придёт сигнал остановки.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := repository.OpenDB(ctx, cfg.DatabaseURI)
	if err != nil {
		return err
	}
	defer db.Close()
	logger.Info("connected to database")

	if err := repository.CreateTables(ctx, db); err != nil {
		return err
	}
	logger.Info("database tables are ready")

	srv := &http.Server{
		Addr:    cfg.RunAddress,
		Handler: handler.NewRouter(db, logger),
	}

	// Сервер работает в отдельной горутине, а мы ждём сигнала остановки.
	errCh := make(chan error, 1)
	go func() {
		logger.Info("starting gophermart", slog.String("address", srv.Addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		logger.Info("shutting down gophermart")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	return srv.Shutdown(shutdownCtx)
}
