// Package auth отвечает за хеширование паролей и JWT-токены.
package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// TokenTTL — сколько живёт токен. Столько же живёт и cookie с ним.
const TokenTTL = 24 * time.Hour

// claims — данные внутри токена: стандартные поля и id пользователя.
type claims struct {
	jwt.RegisteredClaims
	UserID int `json:"user_id"`
}

// MaxPasswordLength — самый длинный пароль в байтах, который умеет хешировать bcrypt.
// Для более длинного bcrypt.GenerateFromPassword вернёт bcrypt.ErrPasswordTooLong.
const MaxPasswordLength = 72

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

// BuildToken создаёт JWT с id пользователя, подписанный ключом secret.
func BuildToken(userID int, secret string) (string, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(TokenTTL)),
		},
		UserID: userID,
	})

	return token.SignedString([]byte(secret))
}

// ParseToken проверяет подпись токена ключом secret и возвращает id пользователя из него.
func ParseToken(tokenString, secret string) (int, error) {
	c := &claims{}

	token, err := jwt.ParseWithClaims(tokenString, c, func(t *jwt.Token) (any, error) {
		// Принимаем только токены, подписанные нашим алгоритмом.
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(secret), nil
	})
	if err != nil {
		return 0, err
	}
	if !token.Valid {
		return 0, errors.New("token is not valid")
	}

	return c.UserID, nil
}
