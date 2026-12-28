package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// ErrOrderUploadedByUser — этот пользователь уже загружал такой номер заказа.
var ErrOrderUploadedByUser = errors.New("order already uploaded by this user")

// ErrOrderUploadedByOther — такой номер заказа уже загрузил другой пользователь.
var ErrOrderUploadedByOther = errors.New("order already uploaded by another user")

// Order — заказ пользователя в том виде, в котором его отдаёт API.
type Order struct {
	Number     string    `json:"number"`
	Status     string    `json:"status"`
	Accrual    *float64  `json:"accrual,omitempty"`
	UploadedAt time.Time `json:"uploaded_at"`
}

// AddOrder сохраняет новый заказ со статусом NEW.
// Если номер уже есть в базе, возвращает ErrOrderUploadedByUser
// или ErrOrderUploadedByOther — в зависимости от того, чей это заказ.
func (s *Storage) AddOrder(ctx context.Context, userID int, number string) error {
	// При повторном номере запрос ничего не вставит, и RowsAffected будет 0.
	query := `INSERT INTO gophermart.orders (number, user_id, status)
		VALUES ($1, $2, 'NEW')
		ON CONFLICT (number) DO NOTHING`

	result, err := s.db.ExecContext(ctx, query, number, userID)
	if err != nil {
		return err
	}

	inserted, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if inserted == 1 {
		return nil
	}

	// Номер уже был — смотрим, кто его загрузил.
	var ownerID int
	err = s.db.QueryRowContext(ctx,
		`SELECT user_id FROM gophermart.orders WHERE number = $1`, number,
	).Scan(&ownerID)
	if err != nil {
		return err
	}

	if ownerID == userID {
		return ErrOrderUploadedByUser
	}
	return ErrOrderUploadedByOther
}

// GetOrders возвращает заказы пользователя, новые — первыми.
func (s *Storage) GetOrders(ctx context.Context, userID int) ([]Order, error) {
	query := `SELECT number, status, accrual, uploaded_at
		FROM gophermart.orders
		WHERE user_id = $1
		ORDER BY uploaded_at DESC`

	rows, err := s.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var orders []Order
	for rows.Next() {
		var o Order
		// accrual может быть NULL — тогда o.Accrual останется nil.
		if err := rows.Scan(&o.Number, &o.Status, &o.Accrual, &o.UploadedAt); err != nil {
			return nil, err
		}
		orders = append(orders, o)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return orders, nil
}

// GetPendingOrders возвращает номера заказов, расчёт по которым ещё не закончен
// (статусы NEW и PROCESSING), — их воркер проверяет в accrual.
func (s *Storage) GetPendingOrders(ctx context.Context) ([]string, error) {
	query := `SELECT number FROM gophermart.orders
		WHERE status IN ('NEW', 'PROCESSING')
		ORDER BY uploaded_at`

	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var numbers []string
	for rows.Next() {
		var number string
		if err := rows.Scan(&number); err != nil {
			return nil, err
		}
		numbers = append(numbers, number)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return numbers, nil
}

// UpdateOrderStatus меняет статус заказа без начисления (PROCESSING или INVALID).
// Заказ в финальном статусе не трогаем.
func (s *Storage) UpdateOrderStatus(ctx context.Context, number, status string) error {
	query := `UPDATE gophermart.orders SET status = $1
		WHERE number = $2 AND status IN ('NEW', 'PROCESSING')`

	_, err := s.db.ExecContext(ctx, query, status, number)
	return err
}

// ProcessOrder в одной транзакции ставит заказу статус PROCESSED с начислением
// и увеличивает баланс владельца заказа.
func (s *Storage) ProcessOrder(ctx context.Context, number string, accrual float64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Если до Commit дело не дошло, отменяем все изменения.
	// После успешного Commit вызов Rollback ничего не делает.
	defer tx.Rollback()

	// Условие по статусу не даст начислить баллы за один заказ дважды:
	// если заказ уже PROCESSED, запрос ничего не обновит.
	var userID int
	err = tx.QueryRowContext(ctx,
		`UPDATE gophermart.orders SET status = 'PROCESSED', accrual = $1
		WHERE number = $2 AND status IN ('NEW', 'PROCESSING')
		RETURNING user_id`,
		accrual, number,
	).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx,
		`UPDATE gophermart.users SET balance = balance + $1 WHERE id = $2`,
		accrual, userID,
	)
	if err != nil {
		return err
	}

	return tx.Commit()
}
