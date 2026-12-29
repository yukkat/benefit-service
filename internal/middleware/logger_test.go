package middleware

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	chimw "github.com/go-chi/chi/v5/middleware"
)

func TestLogger(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))

	handler := chimw.RequestID(Logger(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})))

	req := httptest.NewRequest(http.MethodPost, "/api/user/orders", nil)
	req.Header.Set("X-Request-Id", "test-id")
	handler.ServeHTTP(httptest.NewRecorder(), req)

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("log is not JSON: %v, got %q", err, buf.String())
	}

	want := map[string]any{
		"msg":        "request",
		"method":     "POST",
		"path":       "/api/user/orders",
		"status":     float64(http.StatusTeapot), // числа в JSON разбираются как float64
		"request_id": "test-id",
	}
	for key, value := range want {
		if entry[key] != value {
			t.Errorf("%s: got %v, want %v", key, entry[key], value)
		}
	}
	if _, ok := entry["duration"]; !ok {
		t.Error("duration is missing")
	}
}

func TestLoggerDefaultStatus(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))

	// Хендлер пишет тело, но не вызывает WriteHeader — статус должен быть 200.
	handler := Logger(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatal(err)
	}
	if entry["status"] != float64(http.StatusOK) {
		t.Errorf("got status %v, want 200", entry["status"])
	}
}
