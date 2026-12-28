# Гофермарт

Накопительная система лояльности. Сервис принимает номера заказов пользователей, узнаёт начисления в системе
расчёта баллов (accrual), ведёт баланс и позволяет списывать баллы.

## Запуск

Нужны Go 1.25 и PostgreSQL. Таблицы создаются сами при старте (в схеме `gophermart`).

```
cd cmd/gophermart
go build -buildvcs=false -o gophermart
JWT_SECRET="$(openssl rand -hex 32)" ./gophermart -a :8080 -d "postgresql://user:pass@localhost/praktikum?sslmode=disable" -r http://localhost:8081
```

Настройки (переменная окружения важнее флага):

| Флаг | Переменная окружения     | Что задаёт                         | По умолчанию |
|------|--------------------------|------------------------------------|--------------|
| `-a` | `RUN_ADDRESS`            | адрес и порт сервиса               | `:8080`      |
| `-d` | `DATABASE_URI`           | адрес подключения к PostgreSQL     | —            |
| `-r` | `ACCRUAL_SYSTEM_ADDRESS` | адрес системы расчёта начислений   | —            |
| `-k` | `JWT_SECRET`             | ключ подписи JWT-токенов           | —            |

Без `-d`, `-r` или `-k` сервис не запускается. Ключ JWT лучше передавать через `JWT_SECRET`,
а не флагом: флаги видны в списке процессов.

Систему начислений для локальной проверки можно запустить из `cmd/accrual/`, например:

```
./cmd/accrual/accrual_darwin_arm64 -a localhost:8081 -d "postgresql://user:pass@localhost/praktikum?sslmode=disable"
```

## API

| Метод | Путь                         | Что делает                       |
|-------|------------------------------|----------------------------------|
| POST  | `/api/user/register`         | регистрация                      |
| POST  | `/api/user/login`            | вход                             |
| POST  | `/api/user/orders`           | загрузка номера заказа           |
| GET   | `/api/user/orders`           | список заказов                   |
| GET   | `/api/user/balance`          | текущий баланс                   |
| POST  | `/api/user/balance/withdraw` | списание баллов                  |
| GET   | `/api/user/withdrawals`      | история списаний                 |

Все ручки, кроме регистрации и входа, требуют токен (cookie или заголовок `Authorization`).

## Проверка

```
go vet ./...
go test -race ./...
```

Тесты репозитория и запуска сервиса ходят в настоящий PostgreSQL и без `TEST_DATABASE_URI`
пропускаются. Перед каждым тестом таблицы схемы `gophermart` очищаются, поэтому нужна
отдельная тестовая база:

```
createdb gophermart_test
TEST_DATABASE_URI="postgres://user:pass@localhost:5432/gophermart_test?sslmode=disable" go test -race ./...
```

Покрытие:

```
TEST_DATABASE_URI="..." go test -coverprofile=cover.out ./...
go tool cover -func=cover.out | tail -1   # итог
go tool cover -html=cover.out             # по строкам в браузере
```

## Обновление автотестов из шаблона

```
git remote add -m master template https://github.com/yandex-praktikum/go-musthave-diploma-tpl.git
git fetch template && git checkout template/master .github
```
