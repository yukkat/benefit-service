// Package app собирает зависимости сервиса и запускает его.
package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/yukkat/benefit-service/internal/config"
	"github.com/yukkat/benefit-service/internal/handler"
	"github.com/yukkat/benefit-service/internal/repository"
	"github.com/yukkat/benefit-service/internal/worker"
)

// Таймауты HTTP-сервера. Без них медленный клиент (например, присылающий
// заголовки по байту) может держать соединение сколько угодно долго.
const (
	// readHeaderTimeout — сколько ждём заголовки запроса.
	readHeaderTimeout = 5 * time.Second
	// readTimeout — сколько ждём весь запрос вместе с телом.
	readTimeout = 10 * time.Second
	// writeTimeout — сколько даём на обработку запроса и отправку ответа.
	writeTimeout = 10 * time.Second
	// idleTimeout — сколько держим открытым keep-alive соединение без запросов.
	idleTimeout = 60 * time.Second

	// shutdownTimeout — сколько ждём завершения текущих запросов при остановке.
	shutdownTimeout = 5 * time.Second
)

// Run запускает сервис и блокируется, пока не отменят ctx
// (в main он отменяется по Ctrl+C или SIGTERM).
func Run(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	if cfg.DatabaseURI == "" {
		return errors.New("database URI is not set: use -d flag or DATABASE_URI")
	}
	if cfg.AccrualSystemAddress == "" {
		return errors.New("accrual system address is not set: use -r flag or ACCRUAL_SYSTEM_ADDRESS")
	}
	if cfg.JWTSecret == "" {
		return errors.New("jwt secret is not set: use -k flag or JWT_SECRET")
	}

	// stop отменяет ctx, если сервер упал сам, — так останавливаем воркер.
	ctx, stop := context.WithCancel(ctx)
	defer stop()

	db, err := repository.OpenDB(ctx, cfg.DatabaseURI)
	if err != nil {
		return err
	}
	defer db.Close()
	logger.Info("connected to database")

	storage := repository.NewStorage(db)
	if err := storage.CreateTables(ctx); err != nil {
		return err
	}
	logger.Info("database tables are ready")

	// Воркер начислений работает в фоне, пока не отменён ctx.
	// Канал workerDone закроется, когда воркер завершится.
	workerDone := make(chan struct{})
	go func() {
		worker.Run(ctx, storage, cfg.AccrualSystemAddress, logger)
		close(workerDone)
	}()

	srv := &http.Server{
		Addr:              cfg.RunAddress,
		Handler:           handler.NewRouter(storage, logger, cfg.JWTSecret),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}

	// Сервер работает в отдельной горутине, а мы ждём сигнала остановки.
	// Канал serverDone закроется, когда горутина сервера завершится.
	errCh := make(chan error, 1)
	serverDone := make(chan struct{})
	go func() {
		defer close(serverDone)
		logger.Info("starting gophermart", slog.String("address", srv.Addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		// Сервер упал сам — останавливаем воркер и ждём его,
		// чтобы он не обращался к уже закрытой базе.
		stop()
		<-workerDone
		return err
	case <-ctx.Done():
		logger.Info("shutting down gophermart")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	err = srv.Shutdown(shutdownCtx)
	if err != nil {
		logger.Error("graceful shutdown failed, closing server", slog.Any("error", err))
		if closeErr := srv.Close(); closeErr != nil {
			logger.Error("close server", slog.Any("error", closeErr))
		}
	}

	// Базу закроет defer db.Close() при выходе из Run, поэтому сначала
	// дожидаемся сервера и воркера, чтобы никто не работал с закрытой базой.
	<-serverDone
	// ctx уже отменён, поэтому воркер скоро завершится.
	<-workerDone

	return err
}
