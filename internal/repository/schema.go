package repository

import (
	"context"
	"database/sql"
)

// schemaQueries создают схему и таблицы сервиса, если их ещё нет.
var schemaQueries = []string{
	`CREATE SCHEMA IF NOT EXISTS gophermart`,

	`CREATE TABLE IF NOT EXISTS gophermart.users (
		id            SERIAL PRIMARY KEY,
		login         TEXT UNIQUE NOT NULL,
		password_hash TEXT NOT NULL,
		balance       NUMERIC(12,2) NOT NULL DEFAULT 0,
		withdrawn     NUMERIC(12,2) NOT NULL DEFAULT 0
	)`,

	`CREATE TABLE IF NOT EXISTS gophermart.orders (
		number      TEXT PRIMARY KEY,
		user_id     INT NOT NULL REFERENCES gophermart.users(id),
		status      TEXT NOT NULL,
		accrual     NUMERIC(12,2),
		uploaded_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`,

	`CREATE TABLE IF NOT EXISTS gophermart.withdrawals (
		id           SERIAL PRIMARY KEY,
		user_id      INT NOT NULL REFERENCES gophermart.users(id),
		order_number TEXT NOT NULL,
		sum          NUMERIC(12,2) NOT NULL,
		processed_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`,
}

// CreateTables создаёт схему gophermart и все таблицы сервиса.
// Запросы с IF NOT EXISTS, поэтому вызывать можно при каждом старте.
func CreateTables(ctx context.Context, db *sql.DB) error {
	for _, query := range schemaQueries {
		if _, err := db.ExecContext(ctx, query); err != nil {
			return err
		}
	}
	return nil
}
