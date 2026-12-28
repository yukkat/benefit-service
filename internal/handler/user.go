package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/yukkat/benefit-service/internal/auth"
	"github.com/yukkat/benefit-service/internal/middleware"
	"github.com/yukkat/benefit-service/internal/repository"
)

// Storage — то, что хендлерам нужно от хранилища.
// В работе это *repository.Storage, в тестах — фейк.
type Storage interface {
	CreateUser(ctx context.Context, login, passwordHash string) (int, error)
	GetUserByLogin(ctx context.Context, login string) (int, string, error)
	AddOrder(ctx context.Context, userID int, number string) error
	GetOrders(ctx context.Context, userID int) ([]repository.Order, error)
	GetBalance(ctx context.Context, userID int) (repository.Balance, error)
	Withdraw(ctx context.Context, userID int, order string, sum float64) error
	GetWithdrawals(ctx context.Context, userID int) ([]repository.Withdrawal, error)
}

// Handler хранит зависимости, нужные хендлерам.
type Handler struct {
	storage   Storage
	logger    *slog.Logger
	jwtSecret string // ключ подписи JWT
}

// credentials — тело запросов регистрации и входа.
type credentials struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

// readCredentials разбирает JSON с логином и паролем.
// Возвращает false, если JSON кривой, слишком большой или поля пустые.
func readCredentials(w http.ResponseWriter, r *http.Request) (credentials, bool) {
	var c credentials
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodySize)
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		return c, false
	}
	if c.Login == "" || c.Password == "" {
		return c, false
	}
	return c, true
}

// Register — POST /api/user/register.
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	c, ok := readCredentials(w, r)
	if !ok {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	// Длинный пароль — ошибка клиента, а не сбой сервера, поэтому проверяем
	// до хеширования. len считает байты: русская буква занимает 2 байта.
	if len(c.Password) > auth.MaxPasswordLength {
		http.Error(w, "password is too long: max 72 bytes", http.StatusBadRequest)
		return
	}

	hash, err := auth.HashPassword(c.Password)
	if err != nil {
		h.internalError(w, "hash password", err)
		return
	}

	userID, err := h.storage.CreateUser(r.Context(), c.Login, hash)
	if errors.Is(err, repository.ErrLoginTaken) {
		http.Error(w, "login is already taken", http.StatusConflict)
		return
	}
	if err != nil {
		h.internalError(w, "create user", err)
		return
	}

	h.sendToken(w, r, userID)
}

// Login — POST /api/user/login.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	c, ok := readCredentials(w, r)
	if !ok {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}

	userID, hash, err := h.storage.GetUserByLogin(r.Context(), c.Login)
	if errors.Is(err, repository.ErrUserNotFound) {
		http.Error(w, "wrong login or password", http.StatusUnauthorized)
		return
	}
	if err != nil {
		h.internalError(w, "get user", err)
		return
	}

	if !auth.CheckPassword(hash, c.Password) {
		http.Error(w, "wrong login or password", http.StatusUnauthorized)
		return
	}

	h.sendToken(w, r, userID)
}

// sendToken создаёт токен и отдаёт его в cookie и в заголовке Authorization.
func (h *Handler) sendToken(w http.ResponseWriter, r *http.Request, userID int) {
	token, err := auth.BuildToken(userID, h.jwtSecret)
	if err != nil {
		h.internalError(w, "build token", err)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     middleware.TokenCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true, // JavaScript на странице не может прочитать cookie
		// Браузер не приложит cookie к запросу, пришедшему с чужого сайта.
		SameSite: http.SameSiteStrictMode,
		// По HTTP браузер не отправит cookie с Secure, поэтому ставим его,
		// только когда клиент пришёл по HTTPS.
		Secure: isHTTPS(r),
		// Cookie живёт столько же, сколько токен в ней.
		MaxAge: int(auth.TokenTTL.Seconds()),
	})
	w.Header().Set("Authorization", "Bearer "+token)
	w.WriteHeader(http.StatusOK)
}

// isHTTPS сообщает, что клиент пришёл по HTTPS: либо к нам напрямую по TLS,
// либо через прокси, который снимает TLS и пишет X-Forwarded-Proto.
func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

// internalError пишет ошибку в лог и отвечает клиенту 500.
func (h *Handler) internalError(w http.ResponseWriter, action string, err error) {
	h.logger.Error("internal error", slog.String("action", action), slog.Any("error", err))
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}
