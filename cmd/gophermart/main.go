package main

import (
	"log"
	"log/slog"
	"os"

	"github.com/yukkat/benefit-service/internal/app"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	if err := app.Run(logger); err != nil {
		log.Fatalf("gophermart stopped with error: %v", err)
	}
}
