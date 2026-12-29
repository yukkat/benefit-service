package worker

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeStorage — хранилище для тестов воркера: отдаёт заказы из pending
// и запоминает, какие статусы и начисления воркер сохранил.
type fakeStorage struct {
	pending    []string
	pendingErr error

	statuses map[string]string  // номер заказа -> новый статус
	accruals map[string]float64 // номер заказа -> начисление
}

func newFakeStorage(pending ...string) *fakeStorage {
	return &fakeStorage{
		pending:  pending,
		statuses: map[string]string{},
		accruals: map[string]float64{},
	}
}

func (f *fakeStorage) GetPendingOrders(ctx context.Context) ([]string, error) {
	return f.pending, f.pendingErr
}

func (f *fakeStorage) UpdateOrderStatus(ctx context.Context, number, status string) error {
	f.statuses[number] = status
	return nil
}

func (f *fakeStorage) ProcessOrder(ctx context.Context, number string, accrual float64) error {
	f.statuses[number] = "PROCESSED"
	f.accruals[number] = accrual
	return nil
}

// fakeAccrual — сервер accrual для тестов. Ответ для заказа берётся
// из responses по номеру; calls считает, сколько раз спрашивали про каждый заказ.
type fakeAccrual struct {
	mu        sync.Mutex
	responses map[string]func(w http.ResponseWriter)
	calls     map[string]int
}

func newFakeAccrual(t *testing.T, responses map[string]func(w http.ResponseWriter)) (*fakeAccrual, string) {
	t.Helper()

	a := &fakeAccrual{responses: responses, calls: map[string]int{}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		number := strings.TrimPrefix(r.URL.Path, "/api/orders/")

		a.mu.Lock()
		a.calls[number]++
		a.mu.Unlock()

		respond, ok := responses[number]
		if !ok {
			t.Errorf("unexpected request for order %s", number)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		respond(w)
	}))
	t.Cleanup(server.Close)

	return a, server.URL
}

func (a *fakeAccrual) callsFor(number string) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.calls[number]
}

// Готовые ответы accrual.

func orderJSON(body string) func(w http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(body))
	}
}

func status(code int) func(w http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.WriteHeader(code)
	}
}

func tooManyRequests(retryAfter string) func(w http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.Header().Set("Retry-After", retryAfter)
		w.WriteHeader(http.StatusTooManyRequests)
	}
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestCheckOrdersSavesStatuses(t *testing.T) {
	_, address := newFakeAccrual(t, map[string]func(w http.ResponseWriter){
		"1": orderJSON(`{"order":"1","status":"REGISTERED"}`),
		"2": orderJSON(`{"order":"2","status":"PROCESSING"}`),
		"3": orderJSON(`{"order":"3","status":"INVALID"}`),
		"4": orderJSON(`{"order":"4","status":"PROCESSED","accrual":729.98}`),
		"5": orderJSON(`{"order":"5","status":"SOMETHING_NEW"}`),
	})
	storage := newFakeStorage("1", "2", "3", "4", "5")

	wait := checkOrders(context.Background(), storage, address, testLogger(), retries{})
	if wait != 0 {
		t.Errorf("got wait %s, want 0", wait)
	}

	want := map[string]string{
		"1": "PROCESSING", // REGISTERED у accrual — для нас ещё PROCESSING
		"2": "PROCESSING",
		"3": "INVALID",
		"4": "PROCESSED",
		// "5": неизвестный статус — ничего не сохраняем
	}
	if len(storage.statuses) != len(want) {
		t.Errorf("got statuses %v, want %v", storage.statuses, want)
	}
	for number, status := range want {
		if storage.statuses[number] != status {
			t.Errorf("order %s: got status %q, want %q", number, storage.statuses[number], status)
		}
	}
	if storage.accruals["4"] != 729.98 {
		t.Errorf("order 4: got accrual %v, want 729.98", storage.accruals["4"])
	}
}

func TestCheckOrdersNotRegistered(t *testing.T) {
	// 204 — accrual ещё не знает про заказ: ничего не меняем и проверим позже.
	_, address := newFakeAccrual(t, map[string]func(w http.ResponseWriter){
		"1": status(http.StatusNoContent),
	})
	storage := newFakeStorage("1")
	orderRetries := retries{}

	wait := checkOrders(context.Background(), storage, address, testLogger(), orderRetries)

	if wait != 0 {
		t.Errorf("got wait %s, want 0", wait)
	}
	if len(storage.statuses) != 0 {
		t.Errorf("nothing must be saved, got %v", storage.statuses)
	}
	if !orderRetries.canCheck("1", time.Now()) {
		t.Error("204 is not a failure, order must be checked again on next tick")
	}
}

func TestCheckOrdersTooManyRequests(t *testing.T) {
	// После 429 воркер должен остановиться и не спрашивать про следующие заказы.
	accrual, address := newFakeAccrual(t, map[string]func(w http.ResponseWriter){
		"1": tooManyRequests("30"),
		"2": orderJSON(`{"order":"2","status":"PROCESSED","accrual":1}`),
	})
	storage := newFakeStorage("1", "2")

	wait := checkOrders(context.Background(), storage, address, testLogger(), retries{})

	if wait != 30*time.Second {
		t.Errorf("got wait %s, want 30s", wait)
	}
	if accrual.callsFor("2") != 0 {
		t.Error("order 2 must not be checked after 429")
	}
	if len(storage.statuses) != 0 {
		t.Errorf("nothing must be saved, got %v", storage.statuses)
	}
}

func TestCheckOrdersServerError(t *testing.T) {
	// 500 — ошибка по одному заказу: остальные обрабатываем,
	// а этот откладываем и на следующем проходе не трогаем.
	accrual, address := newFakeAccrual(t, map[string]func(w http.ResponseWriter){
		"1": status(http.StatusInternalServerError),
		"2": orderJSON(`{"order":"2","status":"INVALID"}`),
	})
	storage := newFakeStorage("1", "2")
	orderRetries := retries{}

	wait := checkOrders(context.Background(), storage, address, testLogger(), orderRetries)

	if wait != 0 {
		t.Errorf("got wait %s, want 0", wait)
	}
	if _, ok := storage.statuses["1"]; ok {
		t.Error("order 1 must not be saved after 500")
	}
	if storage.statuses["2"] != "INVALID" {
		t.Errorf("order 2 must be processed, got status %q", storage.statuses["2"])
	}
	if orderRetries.canCheck("1", time.Now()) {
		t.Error("order 1 must be postponed after 500")
	}

	// Клиент сам повторил запрос несколько раз; на втором проходе
	// воркер про заказ 1 не спрашивает, пока не пройдёт пауза.
	callsAfterFirstPass := accrual.callsFor("1")
	checkOrders(context.Background(), storage, address, testLogger(), orderRetries)
	if accrual.callsFor("1") != callsAfterFirstPass {
		t.Error("order 1 must be skipped while it is postponed")
	}
}

func TestCheckOrdersPendingError(t *testing.T) {
	storage := newFakeStorage()
	storage.pendingErr = errors.New("db is down")

	// address пустой: если воркер полезет в accrual, запрос упадёт.
	wait := checkOrders(context.Background(), storage, "", testLogger(), retries{})
	if wait != 0 {
		t.Errorf("got wait %s, want 0", wait)
	}
}

func TestRunStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	done := make(chan struct{})
	go func() {
		Run(ctx, newFakeStorage(), "", testLogger())
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run did not stop after ctx was canceled")
	}
}
