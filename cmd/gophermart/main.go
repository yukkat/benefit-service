package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/yukkat/benefit-service/internal/app"
	"github.com/yukkat/benefit-service/internal/config"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := config.Load(os.Args[1:])
	if errors.Is(err, flag.ErrHelp) {
		// Запустили с -h: справку flag уже напечатал.
		os.Exit(0)
	}
	if err != nil {
		logger.Error("bad flags", slog.Any("error", err))
		os.Exit(2)
	}

	// ctx отменится, когда придёт сигнал остановки.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := app.Run(ctx, cfg, logger); err != nil {
		logger.Error("gophermart stopped with error", slog.Any("error", err))
		stop()
		os.Exit(1)
	}
}
