package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// ErrNotEnoughFunds — на балансе меньше баллов, чем пользователь хочет списать.
var ErrNotEnoughFunds = errors.New("not enough funds")

// Balance — текущий баланс пользователя и сколько всего он списал.
type Balance struct {
	Current   float64 `json:"current"`
	Withdrawn float64 `json:"withdrawn"`
}

// Withdrawal — одно списание баллов.
type Withdrawal struct {
	Order       string    `json:"order"`
	Sum         float64   `json:"sum"`
	ProcessedAt time.Time `json:"processed_at"`
}

// GetBalance возвращает баланс пользователя.
func GetBalance(ctx context.Context, db *sql.DB, userID int) (Balance, error) {
	query := `SELECT balance, withdrawn FROM gophermart.users WHERE id = $1`

	var b Balance
	err := db.QueryRowContext(ctx, query, userID).Scan(&b.Current, &b.Withdrawn)
	return b, err
}

// Withdraw в одной транзакции списывает баллы с баланса и сохраняет запись о списании.
// Если баллов не хватает, возвращает ErrNotEnoughFunds.
func Withdraw(ctx context.Context, db *sql.DB, userID int, order string, sum float64) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Если до Commit дело не дошло, отменяем все изменения.
	defer tx.Rollback()

	// Условие balance >= $1 проверяется в самом UPDATE,
	// поэтому даже одновременные запросы не уведут баланс в минус.
	result, err := tx.ExecContext(ctx,
		`UPDATE gophermart.users
		SET balance = balance - $1, withdrawn = withdrawn + $1
		WHERE id = $2 AND balance >= $1`,
		sum, userID,
	)
	if err != nil {
		return err
	}

	updated, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if updated == 0 {
		return ErrNotEnoughFunds
	}

	_, err = tx.ExecContext(ctx,
		`INSERT INTO gophermart.withdrawals (user_id, order_number, sum)
		VALUES ($1, $2, $3)`,
		userID, order, sum,
	)
	if err != nil {
		return err
	}

	return tx.Commit()
}

// GetWithdrawals возвращает списания пользователя, новые — первыми.
func GetWithdrawals(ctx context.Context, db *sql.DB, userID int) ([]Withdrawal, error) {
	query := `SELECT order_number, sum, processed_at
		FROM gophermart.withdrawals
		WHERE user_id = $1
		ORDER BY processed_at DESC`

	rows, err := db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var withdrawals []Withdrawal
	for rows.Next() {
		var w Withdrawal
		if err := rows.Scan(&w.Order, &w.Sum, &w.ProcessedAt); err != nil {
			return nil, err
		}
		withdrawals = append(withdrawals, w)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return withdrawals, nil
}
