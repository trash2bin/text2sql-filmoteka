package query

import (
	"time"

	"safe-text2sql/internal/config"
)

// Settings это настройки прогона, которые приходят из окружения. Собираются одной
// функцией, потому что копия списка полей в сервере и в сквозных тестах уже
// расходилась: тесты гоняли стартовый текст без правил.
type Settings struct {
	MaxRows       int
	NoPromptRules bool
	MaxQueryCost  float64
	Timeout       time.Duration
	ReplyTimeout  time.Duration
	ExtraTurns    int
	Parallelism   int
}

func SettingsFrom(settings config.Config) Settings {
	return Settings{
		MaxRows:       settings.MaxRows,
		NoPromptRules: !settings.PromptRules,
		MaxQueryCost:  settings.MaxQueryCost,
		Timeout:       settings.AskTimeout,
		ReplyTimeout:  settings.ReplyTimeout,
		ExtraTurns:    settings.ExtraTurns,
		Parallelism:   settings.ToolParallel,
	}
}
