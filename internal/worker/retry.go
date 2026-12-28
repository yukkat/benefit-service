package worker

import "time"

// Если accrual не смог ответить по заказу (5xx или сеть, уже после ретраев
// в клиенте), следующий запрос по этому заказу откладывается.
// Пауза удваивается после каждой новой ошибки: 2с, 4с, 8с, ... но не больше 5 минут.
const (
	orderRetryBase = 2 * time.Second
	orderRetryMax  = 5 * time.Minute
)

// orderRetry — текущая пауза по заказу и время, раньше которого его не проверяем.
type orderRetry struct {
	delay time.Duration
	next  time.Time
}

// retries хранит паузы только для заказов с ошибками.
// Воркер работает в одной горутине, поэтому мьютекс не нужен.
type retries map[string]orderRetry

// canCheck говорит, пора ли снова спрашивать accrual про заказ.
func (r retries) canCheck(number string, now time.Time) bool {
	retry, ok := r[number]
	return !ok || !now.Before(retry.next)
}

// failed удваивает паузу по заказу и возвращает её.
func (r retries) failed(number string, now time.Time) time.Duration {
	retry := r[number]
	if retry.delay == 0 {
		retry.delay = orderRetryBase
	} else {
		retry.delay = min(retry.delay*2, orderRetryMax)
	}
	retry.next = now.Add(retry.delay)
	r[number] = retry
	return retry.delay
}

// succeeded убирает паузу по заказу: accrual снова отвечает.
func (r retries) succeeded(number string) {
	delete(r, number)
}
