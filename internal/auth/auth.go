// Package auth отвечает за хеширование паролей и JWT-токены.
package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// secretKey — ключ для подписи токенов.
const secretKey = "gophermart-secret-key"

// tokenTTL — сколько живёт токен.
const tokenTTL = 24 * time.Hour

// claims — данные внутри токена: стандартные поля и id пользователя.
type claims struct {
	jwt.RegisteredClaims
	UserID int `json:"user_id"`
}

// HashPassword возвращает bcrypt-хеш пароля.
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// CheckPassword сообщает, подходит ли пароль к хешу.
func CheckPassword(hash, password string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}

// BuildToken создаёт подписанный JWT с id пользователя.
func BuildToken(userID int) (string, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(tokenTTL)),
		},
		UserID: userID,
	})

	return token.SignedString([]byte(secretKey))
}

// ParseToken проверяет токен и возвращает id пользователя из него.
func ParseToken(tokenString string) (int, error) {
	c := &claims{}

	token, err := jwt.ParseWithClaims(tokenString, c, func(t *jwt.Token) (any, error) {
		// Принимаем только токены, подписанные нашим алгоритмом.
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(secretKey), nil
	})
	if err != nil {
		return 0, err
	}
	if !token.Valid {
		return 0, errors.New("token is not valid")
	}

	return c.UserID, nil
}
