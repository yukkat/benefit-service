package accrual

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestGetOrder(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/orders/12345678903" {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"order":"12345678903","status":"PROCESSED","accrual":500.5}`))
			return
		}
		w.Header().Set("Retry-After", "10")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()

	info, err := GetOrder(context.Background(), server.URL, "12345678903")
	if err != nil {
		t.Fatal(err)
	}
	if info.Status != "PROCESSED" || info.Accrual != 500.5 {
		t.Errorf("got %+v", info)
	}

	_, err = GetOrder(context.Background(), server.URL, "79927398713")
	var tooMany *TooManyRequestsError
	if !errors.As(err, &tooMany) {
		t.Fatalf("expected TooManyRequestsError, got %v", err)
	}
	if tooMany.RetryAfter != 10*time.Second {
		t.Errorf("got retry after %s, want 10s", tooMany.RetryAfter)
	}
}

func TestGetOrderBadRetryAfter(t *testing.T) {
	tests := []struct {
		name   string
		header string
	}{
		{name: "missing", header: ""},
		{name: "not a number", header: "abc"},
		{name: "zero", header: "0"},
		{name: "negative", header: "-5"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tt.header != "" {
					w.Header().Set("Retry-After", tt.header)
				}
				w.WriteHeader(http.StatusTooManyRequests)
			}))
			defer server.Close()

			_, err := GetOrder(context.Background(), server.URL, "79927398713")
			var tooMany *TooManyRequestsError
			if !errors.As(err, &tooMany) {
				t.Fatalf("expected TooManyRequestsError, got %v", err)
			}
			if tooMany.RetryAfter != defaultRetryAfter {
				t.Errorf("got retry after %s, want %s", tooMany.RetryAfter, defaultRetryAfter)
			}
			if tooMany.HeaderErr == nil {
				t.Error("expected HeaderErr, got nil")
			}
		})
	}
}

func TestParseRetryAfterDate(t *testing.T) {
	now := time.Date(2015, 10, 21, 7, 28, 0, 0, time.UTC)

	wait, err := parseRetryAfter("Wed, 21 Oct 2015 07:29:30 GMT", now)
	if err != nil {
		t.Fatal(err)
	}
	if wait != 90*time.Second {
		t.Errorf("got %s, want 1m30s", wait)
	}

	if _, err := parseRetryAfter("Wed, 21 Oct 2015 07:27:00 GMT", now); err == nil {
		t.Error("expected error for date in the past")
	}
}

func TestGetOrderRetriesOn5xx(t *testing.T) {
	retryBaseDelay = time.Millisecond
	defer func() { retryBaseDelay = 200 * time.Millisecond }()

	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Первые два раза отвечаем 500, на третий — нормальный ответ.
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Write([]byte(`{"order":"12345678903","status":"PROCESSED","accrual":10}`))
	}))
	defer server.Close()

	info, err := GetOrder(context.Background(), server.URL, "12345678903")
	if err != nil {
		t.Fatal(err)
	}
	if info.Status != "PROCESSED" {
		t.Errorf("got %+v", info)
	}
	if calls.Load() != 3 {
		t.Errorf("got %d calls, want 3", calls.Load())
	}
}

func TestGetOrderStopsAfterMaxAttempts(t *testing.T) {
	retryBaseDelay = time.Millisecond
	defer func() { retryBaseDelay = 200 * time.Millisecond }()

	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	_, err := GetOrder(context.Background(), server.URL, "12345678903")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if calls.Load() != maxAttempts {
		t.Errorf("got %d calls, want %d", calls.Load(), maxAttempts)
	}
}

func TestGetOrderNoRetryOn4xx(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()

	if _, err := GetOrder(context.Background(), server.URL, "12345678903"); err == nil {
		t.Fatal("expected error, got nil")
	}
	if calls.Load() != 1 {
		t.Errorf("got %d calls, want 1", calls.Load())
	}
}

func TestGetOrderNoRetryWhenCanceled(t *testing.T) {
	// Пауза большая: если клиент не смотрит на ctx, тест заметно зависнет.
	retryBaseDelay = time.Minute
	defer func() { retryBaseDelay = 200 * time.Millisecond }()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		cancel() // контекст отменили, пока accrual отвечал 500
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	_, err := GetOrder(ctx, server.URL, "12345678903")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if calls.Load() != 1 {
		t.Errorf("got %d calls, want 1", calls.Load())
	}
}
