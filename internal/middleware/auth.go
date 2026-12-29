// Package middleware содержит HTTP middleware сервиса: авторизацию и gzip.
package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/yukkat/benefit-service/internal/auth"
)

// TokenCookieName — имя cookie с JWT.
const TokenCookieName = "token"

// contextKey — свой тип ключа, чтобы не пересечься с чужими ключами в context.
type contextKey string

const userIDKey contextKey = "user_id"

// Auth пропускает запрос дальше, только если в нём есть верный токен.
// Сначала проверяем заголовок Authorization, а если его нет или токен в нём
// не подошёл — cookie. 401 отвечаем, только когда не подошёл ни один.
// id пользователя из токена кладём в context запроса.
// secret — ключ, которым подписаны токены.
func Auth(secret string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Токены из запроса в порядке проверки: заголовок, потом cookie.
			var tokens []string
			if header := r.Header.Get("Authorization"); header != "" {
				tokens = append(tokens, strings.TrimPrefix(header, "Bearer "))
			}
			if cookie, err := r.Cookie(TokenCookieName); err == nil && cookie.Value != "" {
				tokens = append(tokens, cookie.Value)
			}

			for _, token := range tokens {
				userID, err := auth.ParseToken(token, secret)
				if err != nil {
					continue // этот токен не подошёл — пробуем следующий
				}

				ctx := context.WithValue(r.Context(), userIDKey, userID)
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}

			http.Error(w, "unauthorized", http.StatusUnauthorized)
		})
	}
}

// UserIDFromContext достаёт id пользователя, который положил middleware Auth.
func UserIDFromContext(ctx context.Context) int {
	userID, _ := ctx.Value(userIDKey).(int)
	return userID
}
