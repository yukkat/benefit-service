package config

import "testing"

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	want := Config{RunAddress: ":8080"}
	if cfg != want {
		t.Errorf("got %+v, want %+v", cfg, want)
	}
}

func TestLoadFlags(t *testing.T) {
	cfg, err := Load([]string{"-a", ":9090", "-d", "db-flag", "-r", "http://accrual", "-k", "key-flag"})
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		RunAddress:           ":9090",
		DatabaseURI:          "db-flag",
		AccrualSystemAddress: "http://accrual",
		JWTSecret:            "key-flag",
	}
	if cfg != want {
		t.Errorf("got %+v, want %+v", cfg, want)
	}
}

func TestLoadEnvOverridesFlags(t *testing.T) {
	t.Setenv("RUN_ADDRESS", ":7070")
	t.Setenv("DATABASE_URI", "db-env")
	t.Setenv("ACCRUAL_SYSTEM_ADDRESS", "http://accrual-env")
	t.Setenv("JWT_SECRET", "key-env")

	cfg, err := Load([]string{"-a", ":9090", "-d", "db-flag", "-r", "http://accrual", "-k", "key-flag"})
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		RunAddress:           ":7070",
		DatabaseURI:          "db-env",
		AccrualSystemAddress: "http://accrual-env",
		JWTSecret:            "key-env",
	}
	if cfg != want {
		t.Errorf("got %+v, want %+v", cfg, want)
	}
}

func TestLoadBadFlag(t *testing.T) {
	if _, err := Load([]string{"-unknown"}); err == nil {
		t.Error("expected error for unknown flag")
	}
}
