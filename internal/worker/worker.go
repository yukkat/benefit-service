// Package worker — фоновый воркер, который проверяет заказы в accrual
// и обновляет их статусы и балансы пользователей.
package worker

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/yukkat/benefit-service/internal/adapters/accrual"
)

// Storage — то, что воркеру нужно от хранилища.
// В работе это *repository.Storage, в тестах — фейк.
type Storage interface {
	GetPendingOrders(ctx context.Context) ([]string, error)
	UpdateOrderStatus(ctx context.Context, number, status string) error
	ProcessOrder(ctx context.Context, number string, accrual float64) error
}

// checkInterval — как часто воркер проверяет необработанные заказы.
const checkInterval = time.Second

// Run раз в секунду проверяет в accrual заказы со статусами NEW и PROCESSING
// и обновляет их. Работает, пока не отменён ctx.
func Run(ctx context.Context, storage Storage, address string, logger *slog.Logger) {
	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()

	// Время следующей попытки для заказов, по которым accrual выдал ошибку.
	orderRetries := retries{}

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}

		wait := checkOrders(ctx, storage, address, logger, orderRetries)
		if wait == 0 {
			continue
		}

		// accrual попросил подождать — делаем паузу,
		// но выходим сразу, если сервис останавливают.
		logger.Info("accrual asked to wait", slog.Duration("retry_after", wait))
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// checkOrders проверяет все необработанные заказы по одному.
// Заказы, по которым недавно была ошибка, пропускает до их времени в orderRetries.
// Если accrual ответил 429, прекращает проверку и возвращает,
// сколько нужно подождать; иначе возвращает 0.
func checkOrders(ctx context.Context, storage Storage, address string, logger *slog.Logger, orderRetries retries) time.Duration {
	numbers, err := storage.GetPendingOrders(ctx)
	if err != nil {
		logger.Error("get pending orders", slog.Any("error", err))
		return 0
	}

	for _, number := range numbers {
		if !orderRetries.canCheck(number, time.Now()) {
			continue
		}

		info, err := accrual.GetOrder(ctx, address, number)

		var tooMany *accrual.TooManyRequestsError
		if errors.As(err, &tooMany) {
			if tooMany.HeaderErr != nil {
				logger.Warn("bad Retry-After from accrual, using default",
					slog.Any("error", tooMany.HeaderErr),
					slog.Duration("retry_after", tooMany.RetryAfter))
			}
			return tooMany.RetryAfter
		}
		if errors.Is(err, accrual.ErrOrderNotRegistered) {
			// Заказ ещё не появился в accrual — это не сбой, проверим в следующий раз.
			orderRetries.succeeded(number)
			continue
		}
		if ctx.Err() != nil {
			// Сервис останавливают — это не ошибка accrual.
			return 0
		}
		if err != nil {
			delay := orderRetries.failed(number, time.Now())
			logger.Error("get order from accrual",
				slog.String("order", number), slog.Any("error", err),
				slog.Duration("next_try_in", delay))
			continue
		}
		orderRetries.succeeded(number)

		if err := saveOrderInfo(ctx, storage, number, info); err != nil {
			logger.Error("save order status",
				slog.String("order", number), slog.Any("error", err))
		}
	}

	return 0
}

// saveOrderInfo переводит статус accrual в статус нашего заказа и сохраняет его.
func saveOrderInfo(ctx context.Context, storage Storage, number string, info accrual.OrderInfo) error {
	switch info.Status {
	case "REGISTERED", "PROCESSING":
		return storage.UpdateOrderStatus(ctx, number, "PROCESSING")
	case "INVALID":
		return storage.UpdateOrderStatus(ctx, number, "INVALID")
	case "PROCESSED":
		return storage.ProcessOrder(ctx, number, info.Accrual)
	default:
		// Неизвестный статус — ничего не меняем, проверим позже.
		return nil
	}
}
