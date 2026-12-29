package app

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/yukkat/benefit-service/internal/config"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestRunChecksConfig(t *testing.T) {
	full := config.Config{
		RunAddress:           "127.0.0.1:0",
		DatabaseURI:          "postgres://localhost/db",
		AccrualSystemAddress: "http://localhost:8081",
		JWTSecret:            "secret",
	}

	tests := []struct {
		name    string
		change  func(cfg *config.Config)
		wantErr string
	}{
		{name: "no database", change: func(cfg *config.Config) { cfg.DatabaseURI = "" }, wantErr: "database URI"},
		{name: "no accrual", change: func(cfg *config.Config) { cfg.AccrualSystemAddress = "" }, wantErr: "accrual"},
		{name: "no jwt secret", change: func(cfg *config.Config) { cfg.JWTSecret = "" }, wantErr: "jwt secret"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := full
			tt.change(&cfg)

			err := Run(context.Background(), cfg, testLogger())
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("got error %v, want it to mention %q", err, tt.wantErr)
			}
		})
	}
}

func TestRunDatabaseUnreachable(t *testing.T) {
	cfg := config.Config{
		RunAddress:           "127.0.0.1:0",
		DatabaseURI:          "postgres://user:pass@127.0.0.1:1/db?sslmode=disable&connect_timeout=1",
		AccrualSystemAddress: "http://localhost:8081",
		JWTSecret:            "secret",
	}

	if err := Run(context.Background(), cfg, testLogger()); err == nil {
		t.Error("expected error when database is unreachable")
	}
}

// freeAddress возвращает свободный адрес на localhost для сервера в тесте.
func freeAddress(t *testing.T) string {
	t.Helper()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func TestRunServesAndStops(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URI")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URI is not set")
	}

	cfg := config.Config{
		RunAddress:           freeAddress(t),
		DatabaseURI:          dsn,
		AccrualSystemAddress: "http://127.0.0.1:1", // accrual не нужен: воркер просто получит ошибку
		JWTSecret:            "secret",
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	runErr := make(chan error, 1)
	go func() {
		runErr <- Run(ctx, cfg, testLogger())
	}()

	// Ждём, пока сервер начнёт отвечать. Без токена ручка баланса отдаёт 401 —
	// значит, запрос прошёл через роутер и middleware авторизации.
	url := "http://" + cfg.RunAddress + "/api/user/balance"
	var resp *http.Response
	var err error
	for range 50 {
		resp, err = http.Get(url)
		if err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("server did not start: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("got status %d, want 401", resp.StatusCode)
	}

	// Отмена ctx — то же, что Ctrl+C: Run должен спокойно завершиться без ошибки.
	cancel()
	select {
	case err := <-runErr:
		if err != nil {
			t.Errorf("Run returned error: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not stop after ctx was canceled")
	}
}
