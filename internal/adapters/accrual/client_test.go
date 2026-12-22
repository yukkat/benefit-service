package accrual

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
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
