// Package config читает настройки сервиса из флагов и переменных окружения.
package config

import (
	"flag"
	"os"
)

// Config — настройки сервиса.
type Config struct {
	RunAddress           string // адрес и порт запуска сервиса
	DatabaseURI          string // адрес подключения к PostgreSQL
	AccrualSystemAddress string // адрес системы расчёта начислений
	JWTSecret            string // ключ подписи JWT-токенов
}

// Load читает флаги из args (в main это os.Args[1:]), а затем перезаписывает
// их значения переменными окружения, если они заданы.
// Возвращает ошибку, если флаги неверные.
func Load(args []string) (Config, error) {
	var cfg Config

	// Свой набор флагов, а не глобальный flag.CommandLine,
	// чтобы Load можно было вызывать в тестах много раз.
	flags := flag.NewFlagSet("gophermart", flag.ContinueOnError)
	flags.StringVar(&cfg.RunAddress, "a", ":8080", "адрес и порт запуска сервиса")
	flags.StringVar(&cfg.DatabaseURI, "d", "", "адрес подключения к базе данных")
	flags.StringVar(&cfg.AccrualSystemAddress, "r", "", "адрес системы расчёта начислений")
	flags.StringVar(&cfg.JWTSecret, "k", "", "ключ подписи JWT-токенов")
	if err := flags.Parse(args); err != nil {
		return cfg, err
	}

	if env := os.Getenv("RUN_ADDRESS"); env != "" {
		cfg.RunAddress = env
	}
	if env := os.Getenv("DATABASE_URI"); env != "" {
		cfg.DatabaseURI = env
	}
	if env := os.Getenv("ACCRUAL_SYSTEM_ADDRESS"); env != "" {
		cfg.AccrualSystemAddress = env
	}
	if env := os.Getenv("JWT_SECRET"); env != "" {
		cfg.JWTSecret = env
	}

	return cfg, nil
}
