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
func AddOrder(ctx context.Context, db *sql.DB, userID int, number string) error {
	// При повторном номере запрос ничего не вставит, и RowsAffected будет 0.
	query := `INSERT INTO gophermart.orders (number, user_id, status)
		VALUES ($1, $2, 'NEW')
		ON CONFLICT (number) DO NOTHING`

	result, err := db.ExecContext(ctx, query, number, userID)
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
	err = db.QueryRowContext(ctx,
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
func GetOrders(ctx context.Context, db *sql.DB, userID int) ([]Order, error) {
	query := `SELECT number, status, accrual, uploaded_at
		FROM gophermart.orders
		WHERE user_id = $1
		ORDER BY uploaded_at DESC`

	rows, err := db.QueryContext(ctx, query, userID)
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
