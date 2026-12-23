// Package accrual — адаптер к системе расчёта начислений (accrual):
// отправляет ей HTTP-запросы и переводит её ответы в понятные для Go значения.
package accrual

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ErrOrderNotRegistered — accrual пока не знает про этот заказ (ответ 204).
// Это не ошибка заказа: его надо проверить ещё раз позже.
var ErrOrderNotRegistered = errors.New("order is not registered in accrual")

// TooManyRequestsError — accrual попросил подождать (ответ 429).
type TooManyRequestsError struct {
	RetryAfter time.Duration
}

func (e *TooManyRequestsError) Error() string {
	return fmt.Sprintf("too many requests to accrual, retry after %s", e.RetryAfter)
}

// defaultRetryAfter — сколько ждать, если accrual не прислал Retry-After.
const defaultRetryAfter = 60 * time.Second

// OrderInfo — ответ accrual о заказе.
type OrderInfo struct {
	Order   string  `json:"order"`
	Status  string  `json:"status"`
	Accrual float64 `json:"accrual"`
}

// httpClient — клиент с таймаутом, чтобы не зависнуть на медленном ответе.
var httpClient = &http.Client{Timeout: 5 * time.Second}

// GetOrder спрашивает у accrual, что с заказом.
// address — адрес accrual, например http://localhost:8081.
func GetOrder(ctx context.Context, address, number string) (OrderInfo, error) {
	var info OrderInfo

	url := strings.TrimRight(address, "/") + "/api/orders/" + number
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return info, err
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return info, err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
			return info, err
		}
		return info, nil

	case http.StatusNoContent:
		return info, ErrOrderNotRegistered

	case http.StatusTooManyRequests:
		retryAfter := defaultRetryAfter
		// Retry-After — число секунд, например "60".
		if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil {
			retryAfter = time.Duration(seconds) * time.Second
		}
		return info, &TooManyRequestsError{RetryAfter: retryAfter}

	default:
		return info, fmt.Errorf("unexpected status from accrual: %d", resp.StatusCode)
	}
}
