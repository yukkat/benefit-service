package handler

import (
	"context"
	"net/http"
	"strings"

	"github.com/yukkat/benefit-service/internal/auth"
)

// tokenCookieName — имя cookie с JWT.
const tokenCookieName = "token"

// contextKey — свой тип ключа, чтобы не пересечься с чужими ключами в context.
type contextKey string

const userIDKey contextKey = "user_id"

// Auth пропускает запрос дальше, только если в нём есть верный токен.
// Токен ищем в cookie, а если её нет — в заголовке Authorization.
// id пользователя из токена кладём в context запроса.
func Auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := ""
		if cookie, err := r.Cookie(tokenCookieName); err == nil {
			token = cookie.Value
		} else {
			token = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		}

		if token == "" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		userID, err := auth.ParseToken(token)
		if err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		ctx := context.WithValue(r.Context(), userIDKey, userID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// userIDFromContext достаёт id пользователя, который положил middleware Auth.
func userIDFromContext(ctx context.Context) int {
	userID, _ := ctx.Value(userIDKey).(int)
	return userID
}
