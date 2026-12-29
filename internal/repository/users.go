package repository

import (
	"context"
	"database/sql"
	"errors"
)

// ErrLoginTaken — пользователь с таким логином уже существует.
var ErrLoginTaken = errors.New("login is already taken")

// ErrUserNotFound — пользователя с таким логином нет.
var ErrUserNotFound = errors.New("user not found")

// CreateUser добавляет пользователя и возвращает его id.
// Если логин уже занят, возвращает ErrLoginTaken.
func (s *Storage) CreateUser(ctx context.Context, login, passwordHash string) (int, error) {
	// При занятом логине запрос не вставит строку
	// и ничего не вернёт — тогда Scan отдаст sql.ErrNoRows.
	query := `INSERT INTO gophermart.users (login, password_hash)
		VALUES ($1, $2)
		ON CONFLICT (login) DO NOTHING
		RETURNING id`

	var id int
	err := s.db.QueryRowContext(ctx, query, login, passwordHash).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrLoginTaken
	}
	if err != nil {
		return 0, err
	}

	return id, nil
}

// GetUserByLogin возвращает id и хеш пароля пользователя.
// Если пользователя нет, возвращает ErrUserNotFound.
func (s *Storage) GetUserByLogin(ctx context.Context, login string) (int, string, error) {
	query := `SELECT id, password_hash FROM gophermart.users WHERE login = $1`

	var id int
	var passwordHash string
	err := s.db.QueryRowContext(ctx, query, login).Scan(&id, &passwordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", ErrUserNotFound
	}
	if err != nil {
		return 0, "", err
	}

	return id, passwordHash, nil
}
