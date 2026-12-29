package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yukkat/benefit-service/internal/auth"
	"github.com/yukkat/benefit-service/internal/repository"
)

const testSecret = "test-secret"

// errDB — какая-то ошибка базы, на которую хендлер должен ответить 500.
var errDB = errors.New("db is down")

// fakeStorage — хранилище для тестов: отдаёт то, что положили в поля,
// и запоминает, с какими аргументами его вызвали.
type fakeStorage struct {
	createUserID  int
	createUserErr error

	userID       int
	passwordHash string
	getUserErr   error

	addOrderErr error

	orders    []repository.Order
	ordersErr error

	balance    repository.Balance
	balanceErr error

	withdrawErr error

	withdrawals    []repository.Withdrawal
	withdrawalsErr error

	// Что пришло в хранилище.
	gotUserID int
	gotLogin  string
	gotOrder  string
	gotSum    float64
}

func (f *fakeStorage) CreateUser(ctx context.Context, login, passwordHash string) (int, error) {
	f.gotLogin = login
	return f.createUserID, f.createUserErr
}

func (f *fakeStorage) GetUserByLogin(ctx context.Context, login string) (int, string, error) {
	f.gotLogin = login
	return f.userID, f.passwordHash, f.getUserErr
}

func (f *fakeStorage) AddOrder(ctx context.Context, userID int, number string) error {
	f.gotUserID = userID
	f.gotOrder = number
	return f.addOrderErr
}

func (f *fakeStorage) GetOrders(ctx context.Context, userID int) ([]repository.Order, error) {
	f.gotUserID = userID
	return f.orders, f.ordersErr
}

func (f *fakeStorage) GetBalance(ctx context.Context, userID int) (repository.Balance, error) {
	f.gotUserID = userID
	return f.balance, f.balanceErr
}

func (f *fakeStorage) Withdraw(ctx context.Context, userID int, order string, sum float64) error {
	f.gotUserID = userID
	f.gotOrder = order
	f.gotSum = sum
	return f.withdrawErr
}

func (f *fakeStorage) GetWithdrawals(ctx context.Context, userID int) ([]repository.Withdrawal, error) {
	f.gotUserID = userID
	return f.withdrawals, f.withdrawalsErr
}

// doRequest отправляет запрос в роутер с фейковым хранилищем.
// Если userID не 0, добавляет токен этого пользователя.
func doRequest(t *testing.T, storage *fakeStorage, method, path, body string, userID int) *httptest.ResponseRecorder {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := NewRouter(storage, logger, testSecret)

	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if userID != 0 {
		token, err := auth.BuildToken(userID, testSecret)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

// checkToken проверяет, что в ответе есть токен нужного пользователя.
func checkToken(t *testing.T, rec *httptest.ResponseRecorder, wantUserID int) {
	t.Helper()

	token := strings.TrimPrefix(rec.Header().Get("Authorization"), "Bearer ")
	userID, err := auth.ParseToken(token, testSecret)
	if err != nil {
		t.Fatalf("bad token in Authorization header: %v", err)
	}
	if userID != wantUserID {
		t.Errorf("token user id: got %d, want %d", userID, wantUserID)
	}

	cookies := rec.Result().Cookies()
	if len(cookies) == 0 || cookies[0].Value != token {
		t.Fatal("token cookie is missing")
	}
	cookie := cookies[0]
	if !cookie.HttpOnly {
		t.Error("cookie must be HttpOnly")
	}
	if cookie.SameSite != http.SameSiteStrictMode {
		t.Errorf("got SameSite %v, want Strict", cookie.SameSite)
	}
	if cookie.MaxAge != int(auth.TokenTTL.Seconds()) {
		t.Errorf("got MaxAge %d, want %d", cookie.MaxAge, int(auth.TokenTTL.Seconds()))
	}
	// Тестовые запросы идут по HTTP — Secure быть не должно.
	if cookie.Secure {
		t.Error("cookie must not be Secure over HTTP")
	}
}

func TestTokenCookieSecureOverHTTPS(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := NewRouter(&fakeStorage{createUserID: 7}, logger, testSecret)
	body := `{"login":"kate","password":"pass"}`

	tests := []struct {
		name string
		req  *http.Request
	}{
		// httptest.NewRequest с https:// заполняет r.TLS, как при настоящем TLS.
		{name: "tls", req: httptest.NewRequest(http.MethodPost, "https://example.com/api/user/register", strings.NewReader(body))},
		{name: "behind proxy", req: func() *http.Request {
			r := httptest.NewRequest(http.MethodPost, "/api/user/register", strings.NewReader(body))
			r.Header.Set("X-Forwarded-Proto", "https")
			return r
		}()},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, tt.req)

			cookies := rec.Result().Cookies()
			if len(cookies) == 0 {
				t.Fatalf("no cookie, status %d", rec.Code)
			}
			if !cookies[0].Secure {
				t.Error("cookie must be Secure over HTTPS")
			}
		})
	}
}

func TestRegister(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		storage    *fakeStorage
		wantStatus int
	}{
		{name: "ok", body: `{"login":"kate","password":"pass"}`,
			storage: &fakeStorage{createUserID: 7}, wantStatus: http.StatusOK},
		{name: "bad json", body: `{"login":`,
			storage: &fakeStorage{}, wantStatus: http.StatusBadRequest},
		{name: "empty password", body: `{"login":"kate","password":""}`,
			storage: &fakeStorage{}, wantStatus: http.StatusBadRequest},
		{name: "password of max length", body: `{"login":"kate","password":"` + strings.Repeat("a", auth.MaxPasswordLength) + `"}`,
			storage: &fakeStorage{createUserID: 7}, wantStatus: http.StatusOK},
		{name: "password too long", body: `{"login":"kate","password":"` + strings.Repeat("a", auth.MaxPasswordLength+1) + `"}`,
			storage: &fakeStorage{}, wantStatus: http.StatusBadRequest},
		{name: "login taken", body: `{"login":"kate","password":"pass"}`,
			storage: &fakeStorage{createUserErr: repository.ErrLoginTaken}, wantStatus: http.StatusConflict},
		{name: "db error", body: `{"login":"kate","password":"pass"}`,
			storage: &fakeStorage{createUserErr: errDB}, wantStatus: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := doRequest(t, tt.storage, http.MethodPost, "/api/user/register", tt.body, 0)

			if rec.Code != tt.wantStatus {
				t.Fatalf("got status %d, want %d", rec.Code, tt.wantStatus)
			}
			if tt.wantStatus == http.StatusOK {
				checkToken(t, rec, 7)
				if tt.storage.gotLogin != "kate" {
					t.Errorf("got login %q, want kate", tt.storage.gotLogin)
				}
			}
		})
	}
}

func TestLogin(t *testing.T) {
	hash, err := auth.HashPassword("pass")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		body       string
		storage    *fakeStorage
		wantStatus int
	}{
		{name: "ok", body: `{"login":"kate","password":"pass"}`,
			storage: &fakeStorage{userID: 7, passwordHash: hash}, wantStatus: http.StatusOK},
		{name: "wrong password", body: `{"login":"kate","password":"other"}`,
			storage: &fakeStorage{userID: 7, passwordHash: hash}, wantStatus: http.StatusUnauthorized},
		{name: "no such user", body: `{"login":"kate","password":"pass"}`,
			storage: &fakeStorage{getUserErr: repository.ErrUserNotFound}, wantStatus: http.StatusUnauthorized},
		{name: "bad json", body: `not json`,
			storage: &fakeStorage{}, wantStatus: http.StatusBadRequest},
		{name: "db error", body: `{"login":"kate","password":"pass"}`,
			storage: &fakeStorage{getUserErr: errDB}, wantStatus: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := doRequest(t, tt.storage, http.MethodPost, "/api/user/login", tt.body, 0)

			if rec.Code != tt.wantStatus {
				t.Fatalf("got status %d, want %d", rec.Code, tt.wantStatus)
			}
			if tt.wantStatus == http.StatusOK {
				checkToken(t, rec, 7)
			}
		})
	}
}

func TestAuthRequired(t *testing.T) {
	routes := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/user/orders"},
		{http.MethodGet, "/api/user/orders"},
		{http.MethodGet, "/api/user/balance"},
		{http.MethodPost, "/api/user/balance/withdraw"},
		{http.MethodGet, "/api/user/withdrawals"},
	}

	for _, rt := range routes {
		t.Run(rt.method+" "+rt.path, func(t *testing.T) {
			// Без токена.
			rec := doRequest(t, &fakeStorage{}, rt.method, rt.path, "", 0)
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("no token: got status %d, want 401", rec.Code)
			}

			// С токеном, подписанным чужим ключом.
			token, err := auth.BuildToken(7, "other-secret")
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(rt.method, rt.path, nil)
			req.AddCookie(&http.Cookie{Name: "token", Value: token})
			rec = httptest.NewRecorder()
			NewRouter(&fakeStorage{}, slog.New(slog.NewTextHandler(io.Discard, nil)), testSecret).ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("foreign token: got status %d, want 401", rec.Code)
			}
		})
	}
}

func TestUploadOrder(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		storage    *fakeStorage
		wantStatus int
	}{
		{name: "new order", body: "12345678903",
			storage: &fakeStorage{}, wantStatus: http.StatusAccepted},
		{name: "spaces around number", body: " 12345678903\n",
			storage: &fakeStorage{}, wantStatus: http.StatusAccepted},
		{name: "already uploaded by this user", body: "12345678903",
			storage: &fakeStorage{addOrderErr: repository.ErrOrderUploadedByUser}, wantStatus: http.StatusOK},
		{name: "uploaded by another user", body: "12345678903",
			storage: &fakeStorage{addOrderErr: repository.ErrOrderUploadedByOther}, wantStatus: http.StatusConflict},
		{name: "empty body", body: "",
			storage: &fakeStorage{}, wantStatus: http.StatusBadRequest},
		{name: "bad luhn", body: "12345678904",
			storage: &fakeStorage{}, wantStatus: http.StatusUnprocessableEntity},
		{name: "db error", body: "12345678903",
			storage: &fakeStorage{addOrderErr: errDB}, wantStatus: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := doRequest(t, tt.storage, http.MethodPost, "/api/user/orders", tt.body, 7)

			if rec.Code != tt.wantStatus {
				t.Fatalf("got status %d, want %d", rec.Code, tt.wantStatus)
			}
			if tt.wantStatus == http.StatusAccepted {
				if tt.storage.gotUserID != 7 || tt.storage.gotOrder != "12345678903" {
					t.Errorf("storage got user %d order %q", tt.storage.gotUserID, tt.storage.gotOrder)
				}
			}
		})
	}
}

func TestGetOrders(t *testing.T) {
	accrual := 500.5
	uploaded := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	t.Run("orders list", func(t *testing.T) {
		storage := &fakeStorage{orders: []repository.Order{
			{Number: "12345678903", Status: "PROCESSED", Accrual: &accrual, UploadedAt: uploaded},
			{Number: "79927398713", Status: "NEW", UploadedAt: uploaded},
		}}
		rec := doRequest(t, storage, http.MethodGet, "/api/user/orders", "", 7)

		if rec.Code != http.StatusOK {
			t.Fatalf("got status %d, want 200", rec.Code)
		}
		if storage.gotUserID != 7 {
			t.Errorf("storage got user %d, want 7", storage.gotUserID)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
			t.Errorf("got Content-Type %q", ct)
		}

		// accrual у заказа без начисления не должен попадать в JSON.
		want := `[{"number":"12345678903","status":"PROCESSED","accrual":500.5,"uploaded_at":"2026-01-02T03:04:05Z"},` +
			`{"number":"79927398713","status":"NEW","uploaded_at":"2026-01-02T03:04:05Z"}]`
		if got := strings.TrimSpace(rec.Body.String()); got != want {
			t.Errorf("got body\n%s\nwant\n%s", got, want)
		}
	})

	t.Run("no orders", func(t *testing.T) {
		rec := doRequest(t, &fakeStorage{}, http.MethodGet, "/api/user/orders", "", 7)
		if rec.Code != http.StatusNoContent {
			t.Errorf("got status %d, want 204", rec.Code)
		}
	})

	t.Run("db error", func(t *testing.T) {
		rec := doRequest(t, &fakeStorage{ordersErr: errDB}, http.MethodGet, "/api/user/orders", "", 7)
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("got status %d, want 500", rec.Code)
		}
	})
}

func TestGetBalance(t *testing.T) {
	t.Run("ok", func(t *testing.T) {
		storage := &fakeStorage{balance: repository.Balance{Current: 500.5, Withdrawn: 42}}
		rec := doRequest(t, storage, http.MethodGet, "/api/user/balance", "", 7)

		if rec.Code != http.StatusOK {
			t.Fatalf("got status %d, want 200", rec.Code)
		}
		var got repository.Balance
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if got != storage.balance {
			t.Errorf("got %+v, want %+v", got, storage.balance)
		}
		if storage.gotUserID != 7 {
			t.Errorf("storage got user %d, want 7", storage.gotUserID)
		}
	})

	t.Run("db error", func(t *testing.T) {
		rec := doRequest(t, &fakeStorage{balanceErr: errDB}, http.MethodGet, "/api/user/balance", "", 7)
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("got status %d, want 500", rec.Code)
		}
	})
}

func TestWithdraw(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		storage    *fakeStorage
		wantStatus int
	}{
		{name: "ok", body: `{"order":"2377225624","sum":751}`,
			storage: &fakeStorage{}, wantStatus: http.StatusOK},
		{name: "not enough funds", body: `{"order":"2377225624","sum":751}`,
			storage: &fakeStorage{withdrawErr: repository.ErrNotEnoughFunds}, wantStatus: http.StatusPaymentRequired},
		{name: "bad order number", body: `{"order":"2377225625","sum":751}`,
			storage: &fakeStorage{}, wantStatus: http.StatusUnprocessableEntity},
		{name: "zero sum", body: `{"order":"2377225624","sum":0}`,
			storage: &fakeStorage{}, wantStatus: http.StatusBadRequest},
		{name: "bad json", body: `{"order":`,
			storage: &fakeStorage{}, wantStatus: http.StatusBadRequest},
		{name: "db error", body: `{"order":"2377225624","sum":751}`,
			storage: &fakeStorage{withdrawErr: errDB}, wantStatus: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := doRequest(t, tt.storage, http.MethodPost, "/api/user/balance/withdraw", tt.body, 7)

			if rec.Code != tt.wantStatus {
				t.Fatalf("got status %d, want %d", rec.Code, tt.wantStatus)
			}
			if tt.wantStatus == http.StatusOK {
				s := tt.storage
				if s.gotUserID != 7 || s.gotOrder != "2377225624" || s.gotSum != 751 {
					t.Errorf("storage got user %d order %q sum %v", s.gotUserID, s.gotOrder, s.gotSum)
				}
			}
		})
	}
}

func TestGetWithdrawals(t *testing.T) {
	processed := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	t.Run("withdrawals list", func(t *testing.T) {
		storage := &fakeStorage{withdrawals: []repository.Withdrawal{
			{Order: "2377225624", Sum: 500, ProcessedAt: processed},
		}}
		rec := doRequest(t, storage, http.MethodGet, "/api/user/withdrawals", "", 7)

		if rec.Code != http.StatusOK {
			t.Fatalf("got status %d, want 200", rec.Code)
		}
		want := `[{"order":"2377225624","sum":500,"processed_at":"2026-01-02T03:04:05Z"}]`
		if got := strings.TrimSpace(rec.Body.String()); got != want {
			t.Errorf("got body %s, want %s", got, want)
		}
	})

	t.Run("no withdrawals", func(t *testing.T) {
		rec := doRequest(t, &fakeStorage{}, http.MethodGet, "/api/user/withdrawals", "", 7)
		if rec.Code != http.StatusNoContent {
			t.Errorf("got status %d, want 204", rec.Code)
		}
	})

	t.Run("db error", func(t *testing.T) {
		rec := doRequest(t, &fakeStorage{withdrawalsErr: errDB}, http.MethodGet, "/api/user/withdrawals", "", 7)
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("got status %d, want 500", rec.Code)
		}
	})
}
