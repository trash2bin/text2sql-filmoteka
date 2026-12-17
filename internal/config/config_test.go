package config_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/trash2bin/agentygo/llm"
	"github.com/trash2bin/agentygo/store"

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

func TestDialogHistoryLimit(t *testing.T) {
	settings, err := config.Load()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	if settings.DialogHistoryTokens < 1 {
		t.Fatalf("DialogHistoryTokens = %d, want a positive default", settings.DialogHistoryTokens)
	}
	t.Setenv("DIALOG_HISTORY_TOKENS", "много")
	if _, err := config.Load(); err == nil {
		t.Fatal("ожидалась ошибка на нечисловой предел истории")
	}
	t.Setenv("DIALOG_HISTORY_TOKENS", "0")
	if _, err := config.Load(); err == nil {
		t.Fatal("ожидалась ошибка на нулевой предел истории")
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

// search_path подставляется в SET LOCAL, поэтому список схем из окружения не должен
// нести ничего кроме имён.
func TestLoadRejectsSearchPathInjection(t *testing.T) {
	for _, value := range []string{"api, pg_catalog; DROP TABLE api.films", "api,", "api, pg catalog", "api, 9x"} {
		t.Setenv("SEARCH_PATH", value)
		_, err := config.Load()
		if err == nil {
			t.Fatalf("ожидалась ошибка на %q", value)
		}
		if !strings.Contains(err.Error(), "SEARCH_PATH") {
			t.Fatalf("ошибка не называет переменную: %v", err)
		}
	}
}

func TestLoadResourceLimits(t *testing.T) {
	t.Setenv("WORK_MEM_KB", "2048")
	t.Setenv("LOCK_TIMEOUT_MS", "500")
	settings, err := config.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if settings.WorkMemKB != 2048 {
		t.Fatalf("WorkMemKB = %d, ожидалось 2048", settings.WorkMemKB)
	}
	if settings.LockTimeout.Milliseconds() != 500 {
		t.Fatalf("LockTimeout = %v", settings.LockTimeout)
	}
	if settings.SearchPath != "api, pg_catalog" {
		t.Fatalf("SearchPath = %q", settings.SearchPath)
	}
}

// Переключатель правил задаёт режим прогона: опечатка в нём не должна молча
// оставлять правила включёнными.
func TestPromptRulesSwitch(t *testing.T) {
	t.Setenv("PROMPT_RULES", "off")
	settings, err := config.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if settings.PromptRules {
		t.Fatal("PROMPT_RULES=off оставил правила включёнными")
	}
	t.Setenv("PROMPT_RULES", "может быть")
	_, err = config.Load()
	if err == nil || !strings.Contains(err.Error(), "PROMPT_RULES") {
		t.Fatalf("ожидалась ошибка на неизвестное значение: %v", err)
	}
	if !strings.Contains(err.Error(), "on or off") {
		t.Fatalf("ошибка переключателя говорит не про переключатель: %v", err)
	}
}

// Глубина разбора выключена по умолчанию: рассуждение не должно уходить в интерфейс
// без явного включения.
func TestAdminModeSwitch(t *testing.T) {
	settings, err := config.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if settings.AdminMode {
		t.Fatal("ADMIN_MODE не задан, а режим включён")
	}
	t.Setenv("ADMIN_MODE", "on")
	settings, err = config.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !settings.AdminMode {
		t.Fatal("ADMIN_MODE=on оставил режим выключенным")
	}
	t.Setenv("ADMIN_MODE", "иногда")
	if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), "ADMIN_MODE") {
		t.Fatalf("ожидалась ошибка на неизвестное значение: %v", err)
	}
}

// Адрес провайдера не выводится из его имени: иначе опечатка в имени отправила бы
// ключ чужому вендору, а нового провайдера ядра мы бы не узнали.
func TestBaseURLIsNotGuessed(t *testing.T) {
	t.Setenv("LLM_API_KEY", "test-key")
	t.Setenv("LLM_BASE_URL", "")
	for _, provider := range []string{"polza", "nvidia", "openai", "опечатка"} {
		t.Setenv("LLM_PROVIDER", provider)
		settings, err := config.Load()
		if err != nil {
			t.Fatalf("load: %v", err)
		}
		if settings.LLM.BaseURL != "" {
			t.Fatalf("провайдер %q получил адрес %q", provider, settings.LLM.BaseURL)
		}
	}
}

// Профиль исполнения задаётся режимом, а не именем роли: значение вне списка
// роняет старт, потому что от него зависит, какие строки увидит модель.
func TestAgentRole(t *testing.T) {
	cases := []struct {
		value string
		want  string
	}{
		{"", config.ProfileCatalog},
		{"catalog", config.ProfileCatalog},
		{"full", config.ProfileFull},
		{"FULL", config.ProfileFull},
	}
	for _, test := range cases {
		t.Run(test.value, func(t *testing.T) {
			t.Setenv("AGENT_ROLE", test.value)
			settings, err := config.Load()
			if err != nil {
				t.Fatalf("load: %v", err)
			}
			if settings.AgentRole != test.want {
				t.Fatalf("AgentRole = %q, ожидалось %q", settings.AgentRole, test.want)
			}
		})
	}

	t.Run("agent_public", func(t *testing.T) {
		t.Setenv("AGENT_ROLE", "agent_public")
		if _, err := config.Load(); err == nil {
			t.Fatal("имя роли принято вместо режима")
		} else if !strings.Contains(err.Error(), "AGENT_ROLE") {
			t.Fatalf("ошибка не называет настройку: %v", err)
		}
	})
}

// Реестр моделей и план читает ядро: устаревший или несогласованный файл роняет
// старт до первого вопроса, а не отказом слоя llm на живом прогоне.
func TestDefaultModelConfigIsValid(t *testing.T) {
	t.Setenv("MODELS_CONFIG", "")
	t.Setenv("PLAN_CONFIG", "")
	t.Setenv("LLM_PROVIDER", "")
	settings, err := config.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	root := filepath.Join("..", "..")
	models := settings.ModelsConfig
	if !filepath.IsAbs(models) {
		models = filepath.Join(root, models)
	}
	registry, err := llm.LoadRegistry(models)
	if err != nil {
		t.Fatalf("registry: %v", err)
	}
	plan := settings.PlanConfig
	if !filepath.IsAbs(plan) {
		plan = filepath.Join(root, plan)
	}
	budget, err := store.LoadDefaultBudget(plan)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	model, ok := registry.Models[budget.Model]
	if !ok {
		t.Fatalf("модель плана %q не объявлена в реестре", budget.Model)
	}
	if model.Provider != settings.LLM.Provider {
		t.Fatalf("модель плана у провайдера %q, а LLM_PROVIDER %q", model.Provider, settings.LLM.Provider)
	}
	chain, ok := registry.Pools[budget.Pool]
	if !ok || len(chain) == 0 {
		t.Fatalf("пул плана %q не объявлен в реестре", budget.Pool)
	}
	if !slices.Contains(chain, model.Provider) {
		t.Fatalf("провайдер модели %q вне цепочки пула %q: %v", model.Provider, budget.Pool, chain)
	}
	if _, ok := registry.Providers[settings.LLM.Provider]; !ok {
		t.Fatalf("провайдер %q не объявлен в реестре", settings.LLM.Provider)
	}
}
