// Package repository отвечает за работу с базой данных.
package repository

import (
	"context"
	"database/sql"

	// Регистрирует драйвер "pgx" для database/sql.
	_ "github.com/jackc/pgx/v5/stdlib"
)

// Storage — хранилище сервиса в PostgreSQL. Все запросы к базе — его методы.
type Storage struct {
	db *sql.DB
}

// NewStorage создаёт хранилище поверх открытого подключения.
func NewStorage(db *sql.DB) *Storage {
	return &Storage{db: db}
}

// OpenDB открывает подключение к PostgreSQL и проверяет, что база отвечает.
func OpenDB(ctx context.Context, dsn string) (*sql.DB, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}

	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}

	return db, nil
}
