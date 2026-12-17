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
}

// Load читает флаги, а затем перезаписывает их значения
// переменными окружения, если они заданы.
func Load() Config {
	var cfg Config

	flag.StringVar(&cfg.RunAddress, "a", ":8080", "адрес и порт запуска сервиса")
	flag.StringVar(&cfg.DatabaseURI, "d", "", "адрес подключения к базе данных")
	flag.StringVar(&cfg.AccrualSystemAddress, "r", "", "адрес системы расчёта начислений")
	flag.Parse()

	if env := os.Getenv("RUN_ADDRESS"); env != "" {
		cfg.RunAddress = env
	}
	if env := os.Getenv("DATABASE_URI"); env != "" {
		cfg.DatabaseURI = env
	}
	if env := os.Getenv("ACCRUAL_SYSTEM_ADDRESS"); env != "" {
		cfg.AccrualSystemAddress = env
	}

	return cfg
}
