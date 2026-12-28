package handler

import (
	"bytes"
	"compress/gzip"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Все проверки ниже отвечают раньше обращения к базе, поэтому db не нужна.

func TestBodyTooLarge(t *testing.T) {
	h := &Handler{logger: slog.Default(), jwtSecret: "test-secret"}

	// Тело на 1 байт больше лимита. Для JSON — строка внутри поля,
	// чтобы декодер дочитал до лимита, а не споткнулся раньше о синтаксис.
	bigOrder := strings.Repeat("1", maxOrderBodySize+1)
	bigJSON := `{"login":"` + strings.Repeat("a", maxJSONBodySize) + `","password":"p"}`
	// Для списания большое поле — номер заказа, а сумма верная: без лимита
	// хендлер ответил бы 422 (неверный номер), а не 400.
	bigWithdraw := `{"order":"` + strings.Repeat("1", maxJSONBodySize) + `","sum":1}`

	tests := []struct {
		name    string
		handler http.HandlerFunc
		body    string
	}{
		{name: "upload order", handler: h.UploadOrder, body: bigOrder},
		{name: "register", handler: h.Register, body: bigJSON},
		{name: "login", handler: h.Login, body: bigJSON},
		{name: "withdraw", handler: h.Withdraw, body: bigWithdraw},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tt.body))
			tt.handler(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("got status %d, want %d", rec.Code, http.StatusBadRequest)
			}
		})
	}
}

func TestBodyWithinLimitIsRead(t *testing.T) {
	h := &Handler{logger: slog.Default(), jwtSecret: "test-secret"}

	// Номер не проходит проверку Луна, поэтому хендлер вернёт 422 до базы.
	// Главное — тело прочитано и не отклонено как слишком большое.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("12345"))
	h.UploadOrder(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("got status %d, want %d", rec.Code, http.StatusUnprocessableEntity)
	}
}

func TestGzipBodyLimitAfterDecompress(t *testing.T) {
	router := NewRouter(nil, slog.Default(), "test-secret")

	// Сжатое тело маленькое, но после распаковки больше лимита.
	big := `{"login":"` + strings.Repeat("a", 100*maxJSONBodySize) + `","password":"p"}`
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	gz.Write([]byte(big))
	gz.Close()
	if buf.Len() >= maxJSONBodySize {
		t.Fatalf("compressed body is %d bytes, want less than limit", buf.Len())
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/user/register", &buf)
	req.Header.Set("Content-Encoding", "gzip")
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want %d", rec.Code, http.StatusBadRequest)
	}
}
