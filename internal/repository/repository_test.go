package repository

import (
	"context"
	"errors"
	"os"
	"testing"
)

// Тесты репозитория ходят в настоящий PostgreSQL. Адрес базы берётся
// из TEST_DATABASE_URI; если переменная не задана, тесты пропускаются.
//
// ВНИМАНИЕ: перед каждым тестом таблицы схемы gophermart очищаются,
// поэтому указывайте отдельную тестовую базу, например:
//
//	TEST_DATABASE_URI="postgres://postgres:pass@localhost:5432/gophermart_test?sslmode=disable" go test ./internal/repository

// newTestStorage подключается к тестовой базе, создаёт таблицы и очищает их.
func newTestStorage(t *testing.T) *Storage {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URI")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URI is not set")
	}

	ctx := context.Background()
	db, err := OpenDB(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	s := NewStorage(db)
	if err := s.CreateTables(ctx); err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx,
		`TRUNCATE gophermart.withdrawals, gophermart.orders, gophermart.users RESTART IDENTITY`)
	if err != nil {
		t.Fatal(err)
	}

	return s
}

// createUser — короткая запись для создания пользователя в тестах.
func createUser(t *testing.T, s *Storage, login string) int {
	t.Helper()

	id, err := s.CreateUser(context.Background(), login, "hash-"+login)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// addProcessedOrder добавляет заказ и начисляет за него баллы.
func addProcessedOrder(t *testing.T, s *Storage, userID int, number string, accrual float64) {
	t.Helper()

	ctx := context.Background()
	if err := s.AddOrder(ctx, userID, number); err != nil {
		t.Fatal(err)
	}
	if err := s.ProcessOrder(ctx, number, accrual); err != nil {
		t.Fatal(err)
	}
}

func TestOpenDBBadAddress(t *testing.T) {
	// Порт 1 никто не слушает — подключение должно сразу вернуть ошибку.
	_, err := OpenDB(context.Background(), "postgres://user:pass@127.0.0.1:1/db?sslmode=disable&connect_timeout=1")
	if err == nil {
		t.Fatal("expected error for unreachable database")
	}
}

func TestUsers(t *testing.T) {
	s := newTestStorage(t)
	ctx := context.Background()

	id := createUser(t, s, "kate")

	if _, err := s.CreateUser(ctx, "kate", "other-hash"); !errors.Is(err, ErrLoginTaken) {
		t.Errorf("second user with same login: got %v, want ErrLoginTaken", err)
	}

	gotID, hash, err := s.GetUserByLogin(ctx, "kate")
	if err != nil {
		t.Fatal(err)
	}
	if gotID != id || hash != "hash-kate" {
		t.Errorf("got id %d hash %q, want id %d hash %q", gotID, hash, id, "hash-kate")
	}

	if _, _, err := s.GetUserByLogin(ctx, "nobody"); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("unknown login: got %v, want ErrUserNotFound", err)
	}
}

func TestAddOrder(t *testing.T) {
	s := newTestStorage(t)
	ctx := context.Background()
	kate := createUser(t, s, "kate")
	anna := createUser(t, s, "anna")

	if err := s.AddOrder(ctx, kate, "12345678903"); err != nil {
		t.Fatal(err)
	}
	if err := s.AddOrder(ctx, kate, "12345678903"); !errors.Is(err, ErrOrderUploadedByUser) {
		t.Errorf("same user again: got %v, want ErrOrderUploadedByUser", err)
	}
	if err := s.AddOrder(ctx, anna, "12345678903"); !errors.Is(err, ErrOrderUploadedByOther) {
		t.Errorf("another user: got %v, want ErrOrderUploadedByOther", err)
	}
}

func TestGetOrders(t *testing.T) {
	s := newTestStorage(t)
	ctx := context.Background()
	kate := createUser(t, s, "kate")
	anna := createUser(t, s, "anna")

	orders, err := s.GetOrders(ctx, kate)
	if err != nil {
		t.Fatal(err)
	}
	if len(orders) != 0 {
		t.Fatalf("new user must have no orders, got %v", orders)
	}

	addProcessedOrder(t, s, kate, "12345678903", 100)
	if err := s.AddOrder(ctx, kate, "79927398713"); err != nil {
		t.Fatal(err)
	}
	// Чужой заказ не должен попасть в список.
	if err := s.AddOrder(ctx, anna, "2377225624"); err != nil {
		t.Fatal(err)
	}

	orders, err = s.GetOrders(ctx, kate)
	if err != nil {
		t.Fatal(err)
	}
	if len(orders) != 2 {
		t.Fatalf("got %d orders, want 2: %+v", len(orders), orders)
	}

	// Новые — первыми.
	if orders[0].Number != "79927398713" || orders[1].Number != "12345678903" {
		t.Errorf("wrong order: %s, %s", orders[0].Number, orders[1].Number)
	}
	if orders[0].Status != "NEW" || orders[0].Accrual != nil {
		t.Errorf("new order: got status %q accrual %v", orders[0].Status, orders[0].Accrual)
	}
	if orders[1].Status != "PROCESSED" || orders[1].Accrual == nil || *orders[1].Accrual != 100 {
		t.Errorf("processed order: got status %q accrual %v", orders[1].Status, orders[1].Accrual)
	}
}

func TestPendingOrdersAndStatuses(t *testing.T) {
	s := newTestStorage(t)
	ctx := context.Background()
	kate := createUser(t, s, "kate")

	for _, number := range []string{"1", "2", "3", "4"} {
		if err := s.AddOrder(ctx, kate, number); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.UpdateOrderStatus(ctx, "2", "PROCESSING"); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateOrderStatus(ctx, "3", "INVALID"); err != nil {
		t.Fatal(err)
	}
	if err := s.ProcessOrder(ctx, "4", 10); err != nil {
		t.Fatal(err)
	}

	// Ждут проверки только NEW и PROCESSING, в порядке загрузки.
	pending, err := s.GetPendingOrders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 2 || pending[0] != "1" || pending[1] != "2" {
		t.Errorf("got pending %v, want [1 2]", pending)
	}

	// Финальный статус менять нельзя.
	if err := s.UpdateOrderStatus(ctx, "3", "PROCESSING"); err != nil {
		t.Fatal(err)
	}
	orders, err := s.GetOrders(ctx, kate)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range orders {
		if o.Number == "3" && o.Status != "INVALID" {
			t.Errorf("final status was changed to %q", o.Status)
		}
	}
}

func TestProcessOrderAddsBalanceOnce(t *testing.T) {
	s := newTestStorage(t)
	ctx := context.Background()
	kate := createUser(t, s, "kate")

	addProcessedOrder(t, s, kate, "12345678903", 729.98)
	// Повторное начисление за тот же заказ не должно увеличить баланс.
	if err := s.ProcessOrder(ctx, "12345678903", 729.98); err != nil {
		t.Fatal(err)
	}
	// Заказа нет — ничего не делаем и не падаем.
	if err := s.ProcessOrder(ctx, "404", 1); err != nil {
		t.Fatal(err)
	}

	balance, err := s.GetBalance(ctx, kate)
	if err != nil {
		t.Fatal(err)
	}
	if balance.Current != 729.98 || balance.Withdrawn != 0 {
		t.Errorf("got balance %+v, want current 729.98 withdrawn 0", balance)
	}
}

func TestWithdraw(t *testing.T) {
	s := newTestStorage(t)
	ctx := context.Background()
	kate := createUser(t, s, "kate")
	addProcessedOrder(t, s, kate, "12345678903", 500)

	withdrawals, err := s.GetWithdrawals(ctx, kate)
	if err != nil {
		t.Fatal(err)
	}
	if len(withdrawals) != 0 {
		t.Fatalf("got withdrawals %v, want none", withdrawals)
	}

	if err := s.Withdraw(ctx, kate, "2377225624", 200); err != nil {
		t.Fatal(err)
	}
	if err := s.Withdraw(ctx, kate, "79927398713", 100); err != nil {
		t.Fatal(err)
	}

	// Больше, чем осталось (200), — ошибка, и ничего не меняется.
	if err := s.Withdraw(ctx, kate, "1", 201); !errors.Is(err, ErrNotEnoughFunds) {
		t.Errorf("got %v, want ErrNotEnoughFunds", err)
	}

	balance, err := s.GetBalance(ctx, kate)
	if err != nil {
		t.Fatal(err)
	}
	if balance.Current != 200 || balance.Withdrawn != 300 {
		t.Errorf("got balance %+v, want current 200 withdrawn 300", balance)
	}

	withdrawals, err = s.GetWithdrawals(ctx, kate)
	if err != nil {
		t.Fatal(err)
	}
	if len(withdrawals) != 2 {
		t.Fatalf("got %d withdrawals, want 2: %+v", len(withdrawals), withdrawals)
	}
	// Новые — первыми.
	if withdrawals[0].Order != "79927398713" || withdrawals[0].Sum != 100 {
		t.Errorf("first withdrawal: got %+v", withdrawals[0])
	}
	if withdrawals[1].Order != "2377225624" || withdrawals[1].Sum != 200 {
		t.Errorf("second withdrawal: got %+v", withdrawals[1])
	}
}
