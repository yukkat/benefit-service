// Package accrual — адаптер к системе расчёта начислений (accrual):
// отправляет ей HTTP-запросы и переводит её ответы в понятные для Go значения.
package accrual

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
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
	// HeaderErr — почему не удалось разобрать заголовок Retry-After.
	// Если не nil, RetryAfter равен defaultRetryAfter.
	HeaderErr error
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

// Ретраи при 5xx и сетевых ошибках: всего до maxAttempts попыток,
// пауза перед повтором растёт вдвое (retryBaseDelay, 2*retryBaseDelay, ...)
// плюс случайная добавка до половины паузы, чтобы запросы не шли пачкой.
// retryBaseDelay — переменная, чтобы в тестах не ждать по-настоящему.
const maxAttempts = 3

var retryBaseDelay = 200 * time.Millisecond

// GetOrder спрашивает у accrual, что с заказом.
// address — адрес accrual, например http://localhost:8081.
// При ответе 5xx или сетевой ошибке делает несколько повторов с паузой,
// но сразу выходит, если ctx отменён.
func GetOrder(ctx context.Context, address, number string) (OrderInfo, error) {
	url := strings.TrimRight(address, "/") + "/api/orders/" + number

	for attempt := 1; ; attempt++ {
		info, retry, err := getOrderOnce(ctx, url)
		if !retry || attempt == maxAttempts {
			return info, err
		}

		delay := retryBaseDelay << (attempt - 1)
		delay += rand.N(delay/2 + 1)

		select {
		case <-ctx.Done():
			return info, ctx.Err()
		case <-time.After(delay):
		}
	}
}

// getOrderOnce делает один запрос в accrual.
// retry == true значит, что ошибку стоит повторить: это 5xx или сетевая ошибка.
func getOrderOnce(ctx context.Context, url string) (info OrderInfo, retry bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return info, false, err
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		// Если ctx отменён или истёк, повторять бесполезно.
		return info, ctx.Err() == nil, err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
			return info, false, err
		}
		return info, false, nil

	case http.StatusNoContent:
		return info, false, ErrOrderNotRegistered

	case http.StatusTooManyRequests:
		retryAfter, err := parseRetryAfter(resp.Header.Get("Retry-After"), time.Now())
		if err != nil {
			return info, false, &TooManyRequestsError{RetryAfter: defaultRetryAfter, HeaderErr: err}
		}
		return info, false, &TooManyRequestsError{RetryAfter: retryAfter}

	default:
		err := fmt.Errorf("unexpected status from accrual: %d", resp.StatusCode)
		return info, resp.StatusCode >= 500, err
	}
}

// parseRetryAfter разбирает заголовок Retry-After.
// По RFC 7231 это либо число секунд ("60"), либо HTTP-дата
// ("Wed, 21 Oct 2015 07:28:00 GMT"). now нужен, чтобы посчитать паузу до даты.
// Пауза должна быть положительной, иначе возвращается ошибка.
func parseRetryAfter(value string, now time.Time) (time.Duration, error) {
	if value == "" {
		return 0, errors.New("retry-after header is missing")
	}

	if seconds, err := strconv.Atoi(value); err == nil {
		if seconds <= 0 {
			return 0, fmt.Errorf("retry-after must be positive, got %q", value)
		}
		return time.Duration(seconds) * time.Second, nil
	}

	date, err := http.ParseTime(value)
	if err != nil {
		return 0, fmt.Errorf("retry-after is neither seconds nor http-date: %q", value)
	}
	wait := date.Sub(now)
	if wait <= 0 {
		return 0, fmt.Errorf("retry-after date is in the past: %q", value)
	}
	return wait, nil
}
