package middleware

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/yukkat/benefit-service/internal/auth"
)

const testSecret = "test-secret"

func TestAuth(t *testing.T) {
	good := func(userID int) string {
		token, err := auth.BuildToken(userID, testSecret)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	// Токен, подписанный чужим ключом, — как устаревший или поддельный.
	bad, err := auth.BuildToken(99, "other-secret")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		header     string
		cookie     string
		wantStatus int
		wantUserID int
	}{
		{name: "nothing", wantStatus: http.StatusUnauthorized},
		{name: "good header", header: "Bearer " + good(1), wantStatus: http.StatusOK, wantUserID: 1},
		{name: "header without Bearer", header: good(1), wantStatus: http.StatusOK, wantUserID: 1},
		{name: "good cookie", cookie: good(2), wantStatus: http.StatusOK, wantUserID: 2},
		{name: "good header and good cookie: header wins", header: "Bearer " + good(1), cookie: good(2),
			wantStatus: http.StatusOK, wantUserID: 1},
		{name: "good header and stale cookie", header: "Bearer " + good(1), cookie: bad,
			wantStatus: http.StatusOK, wantUserID: 1},
		{name: "bad header and good cookie", header: "Bearer " + bad, cookie: good(2),
			wantStatus: http.StatusOK, wantUserID: 2},
		{name: "bad header and bad cookie", header: "Bearer " + bad, cookie: bad,
			wantStatus: http.StatusUnauthorized},
		{name: "garbage header", header: "Bearer not-a-token", wantStatus: http.StatusUnauthorized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := Auth(testSecret)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Write([]byte(strconv.Itoa(UserIDFromContext(r.Context()))))
			}))

			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}
			if tt.cookie != "" {
				req.AddCookie(&http.Cookie{Name: TokenCookieName, Value: tt.cookie})
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("got status %d, want %d", rec.Code, tt.wantStatus)
			}
			if tt.wantStatus == http.StatusOK && rec.Body.String() != strconv.Itoa(tt.wantUserID) {
				t.Errorf("got user id %s, want %d", rec.Body.String(), tt.wantUserID)
			}
		})
	}
}
