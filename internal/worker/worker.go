// Package worker — фоновый воркер, который проверяет заказы в accrual
// и обновляет их статусы и балансы пользователей.
package worker

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"github.com/yukkat/benefit-service/internal/adapters/accrual"
	"github.com/yukkat/benefit-service/internal/repository"
)

// checkInterval — как часто воркер проверяет необработанные заказы.
const checkInterval = time.Second

// Run раз в секунду проверяет в accrual заказы со статусами NEW и PROCESSING
// и обновляет их. Работает, пока не отменён ctx.
func Run(ctx context.Context, db *sql.DB, address string, logger *slog.Logger) {
	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}

		wait := checkOrders(ctx, db, address, logger)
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
// Если accrual ответил 429, прекращает проверку и возвращает,
// сколько нужно подождать; иначе возвращает 0.
func checkOrders(ctx context.Context, db *sql.DB, address string, logger *slog.Logger) time.Duration {
	numbers, err := repository.GetPendingOrders(ctx, db)
	if err != nil {
		logger.Error("get pending orders", slog.Any("error", err))
		return 0
	}

	for _, number := range numbers {
		info, err := accrual.GetOrder(ctx, address, number)

		var tooMany *accrual.TooManyRequestsError
		if errors.As(err, &tooMany) {
			return tooMany.RetryAfter
		}
		if errors.Is(err, accrual.ErrOrderNotRegistered) {
			// Заказ ещё не появился в accrual — проверим в следующий раз.
			continue
		}
		if err != nil {
			logger.Error("get order from accrual",
				slog.String("order", number), slog.Any("error", err))
			continue
		}

		if err := saveOrderInfo(ctx, db, number, info); err != nil {
			logger.Error("save order status",
				slog.String("order", number), slog.Any("error", err))
		}
	}

	return 0
}

// saveOrderInfo переводит статус accrual в статус нашего заказа и сохраняет его.
func saveOrderInfo(ctx context.Context, db *sql.DB, number string, info accrual.OrderInfo) error {
	switch info.Status {
	case "REGISTERED", "PROCESSING":
		return repository.UpdateOrderStatus(ctx, db, number, "PROCESSING")
	case "INVALID":
		return repository.UpdateOrderStatus(ctx, db, number, "INVALID")
	case "PROCESSED":
		return repository.ProcessOrder(ctx, db, number, info.Accrual)
	default:
		// Неизвестный статус — ничего не меняем, проверим позже.
		return nil
	}
}
