package config_test

import (
	"strings"
	"testing"

	"safe-text2sql/internal/config"
)

// Потолки и пределы участвуют в защите: нечитаемое значение обязано ронять старт.
func TestLoadRejectsNonNumericLimit(t *testing.T) {
	t.Setenv("MAX_ROWS", "сто")
	_, err := config.Load()
	if err == nil {
		t.Fatal("ожидалась ошибка на нечисловой потолок")
	}
	if !strings.Contains(err.Error(), "MAX_ROWS") {
		t.Fatalf("ошибка не называет переменную: %v", err)
	}
}

func TestLoadRejectsNonFiniteCost(t *testing.T) {
	for _, value := range []string{"NaN", "+Inf", "Infinity"} {
		t.Setenv("MAX_QUERY_COST", value)
		_, err := config.Load()
		if err == nil {
			t.Fatalf("ожидалась ошибка на %q", value)
		}
		if !strings.Contains(err.Error(), "MAX_QUERY_COST") {
			t.Fatalf("ошибка не называет переменную: %v", err)
		}
	}
}

func TestLoadDefaults(t *testing.T) {
	t.Setenv("MAX_ROWS", "")
	t.Setenv("REPLY_TIMEOUT_MS", "")
	settings, err := config.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if settings.MaxRows != 100 {
		t.Fatalf("MaxRows = %d, ожидалось 100", settings.MaxRows)
	}
	if settings.ReplyTimeout.Milliseconds() != 600000 {
		t.Fatalf("ReplyTimeout = %v, ожидалось 600000 мс", settings.ReplyTimeout)
	}
}
