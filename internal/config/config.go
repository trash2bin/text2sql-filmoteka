// Пакет config собирает настройки приложения из окружения и файла .env.
package config

import (
	"bufio"
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	AgentDSN string
	AdminDSN string
	// AgentRole это роль, на которую переключается транзакция: agent_public или
	// agent_full. Настройка называет режим, а не роль, чтобы опечатка роняла старт.
	AgentRole      string
	StaticDir      string
	Addr           string
	MaxRows        int
	MaxResultBytes int
	MaxQueryCost   float64
	StatementLimit time.Duration
	LockTimeout    time.Duration
	WorkMemKB      int
	SearchPath     string
	PromptRules    bool
	AdminMode      bool
	QuestionMax    int
	AskTimeout     time.Duration
	ReplyTimeout   time.Duration
	ModelsConfig   string
	PlanConfig     string
	StoreDir       string
	ExtraTurns     int
	ToolParallel   int
	// DialogHistoryTokens предел истории разговора в токен-эквиваленте.
	DialogHistoryTokens int
	LLM                 LLM
}

type LLM struct {
	Provider string
	BaseURL  string
	APIKey   string
	Model    string
	Timeout  time.Duration
	StubSQL  string
	Script   string
}

func Load() (Config, error) {
	loadDotEnv(".env")

	values := &reader{}
	config := Config{
		AgentDSN: env("DATABASE_AGENT_DSN",
			"postgres://agent_login:agent_dev_password@127.0.0.1:55432/filmoteka?sslmode=disable"),
		AdminDSN: env("DATABASE_ADMIN_DSN",
			"postgres://film_admin:admin_dev_password@127.0.0.1:55432/filmoteka?sslmode=disable"),
		AgentRole:           values.profile("AGENT_ROLE", "catalog"),
		StaticDir:           env("STATIC_DIR", "web/dist"),
		Addr:                env("ADDR", "127.0.0.1:8080"),
		MaxRows:             values.integer("MAX_ROWS", 100),
		MaxResultBytes:      values.integer("MAX_RESULT_BYTES", 256<<10),
		MaxQueryCost:        values.decimal("MAX_QUERY_COST", 5000),
		StatementLimit:      values.millis("STATEMENT_TIMEOUT_MS", 2000),
		LockTimeout:         values.millis("LOCK_TIMEOUT_MS", 1000),
		WorkMemKB:           values.integer("WORK_MEM_KB", 4096),
		SearchPath:          env("SEARCH_PATH", "api, pg_catalog"),
		PromptRules:         values.on("PROMPT_RULES", true),
		AdminMode:           values.on("ADMIN_MODE", false),
		QuestionMax:         values.integer("QUESTION_MAX_RUNES", 500),
		AskTimeout:          values.millis("ASK_TIMEOUT_MS", 60000),
		ReplyTimeout:        values.millis("REPLY_TIMEOUT_MS", 600000),
		ModelsConfig:        env("MODELS_CONFIG", "configs/models.json"),
		PlanConfig:          env("PLAN_CONFIG", "configs/plan.json"),
		StoreDir:            env("STORE_DIR", ""),
		ExtraTurns:          values.integer("EXTRA_TURNS", 2),
		ToolParallel:        values.integer("TOOL_PARALLELISM", 1),
		DialogHistoryTokens: values.integer("DIALOG_HISTORY_TOKENS", 50000),
		LLM: LLM{
			Provider: env("LLM_PROVIDER", "polza"),
			BaseURL:  env("LLM_BASE_URL", ""),
			APIKey:   env("LLM_API_KEY", ""),
			Model:    env("LLM_MODEL", ""),
			Timeout:  values.millis("LLM_TIMEOUT_MS", 30000),
			StubSQL:  env("LLM_STUB_SQL", ""),
			Script:   env("LLM_SCRIPT", ""),
		},
	}
	if values.err != nil {
		return Config{}, values.err
	}

	if config.AgentRole == "" {
		return Config{}, errors.New("config: AGENT_ROLE must be catalog or full")
	}
	if config.MaxRows < 1 {
		return Config{}, errors.New("config: MAX_ROWS must be positive")
	}
	if config.MaxResultBytes < 1 {
		return Config{}, errors.New("config: MAX_RESULT_BYTES must be positive")
	}
	if config.MaxQueryCost <= 0 {
		return Config{}, errors.New("config: MAX_QUERY_COST must be positive")
	}
	if config.DialogHistoryTokens < 1 {
		return Config{}, errors.New("config: DIALOG_HISTORY_TOKENS must be positive")
	}
	if config.QuestionMax < 1 {
		return Config{}, errors.New("config: QUESTION_MAX_RUNES must be positive")
	}
	if config.AskTimeout <= 0 {
		return Config{}, errors.New("config: ASK_TIMEOUT_MS must be positive")
	}
	if config.LockTimeout <= 0 {
		return Config{}, errors.New("config: LOCK_TIMEOUT_MS must be positive")
	}
	if config.WorkMemKB < 1 {
		return Config{}, errors.New("config: WORK_MEM_KB must be positive")
	}
	if !validSearchPath(config.SearchPath) {
		return Config{}, fmt.Errorf("config: SEARCH_PATH is not a list of schema names: %q", config.SearchPath)
	}
	switch config.ViewSchema() {
	case "pg_catalog", "information_schema", "pg_toast":
		return Config{}, fmt.Errorf("config: SEARCH_PATH starts with a system schema: %q", config.SearchPath)
	}
	if config.ReplyTimeout <= 0 {
		return Config{}, errors.New("config: REPLY_TIMEOUT_MS must be positive")
	}
	if config.ToolParallel < 1 {
		config.ToolParallel = 1
	}
	return config, nil
}

// Два профиля исполнения: публичная витрина и полный доступ к личному.
const (
	ProfileCatalog = "agent_public"
	ProfileFull    = "agent_full"
)

// Ключ провайдера: без него работает подстановка и вопросы получают отказ.
func (l LLM) ModelReady() bool { return l.APIKey != "" }

func env(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && value != "" {
		return value
	}
	return fallback
}

// reader читает числа из окружения и запоминает первую ошибку: потолки и пределы
// участвуют в защите, поэтому нечитаемое значение роняет старт, а не берёт дефолт.
type reader struct {
	err error
}

func (r *reader) integer(key string, fallback int) int {
	value, ok := os.LookupEnv(key)
	if !ok || value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		r.record(key, value)
		return fallback
	}
	return parsed
}

func (r *reader) millis(key string, fallback int) time.Duration {
	return time.Duration(r.integer(key, fallback)) * time.Millisecond
}

// читает переключатель: пустое значение и "on" включают, "off" выключает,
// остальное роняет старт, потому что это часть прогона, а не вкус.
func (r *reader) on(key string, fallback bool) bool {
	value, ok := os.LookupEnv(key)
	if !ok || value == "" {
		return fallback
	}
	switch strings.ToLower(value) {
	case "on", "1", "true":
		return true
	case "off", "0", "false":
		return false
	default:
		r.recordAs(key, value, "on or off")
		return fallback
	}
}

// читает режим (catalog или full) и переводит его в имя роли: неизвестное
// значение роняет старт, потому что от него зависит, какие строки увидит модель.
func (r *reader) profile(key, fallback string) string {
	value, ok := os.LookupEnv(key)
	if !ok || value == "" {
		value = fallback
	}
	switch strings.ToLower(value) {
	case "catalog":
		return ProfileCatalog
	case "full":
		return ProfileFull
	default:
		r.recordAs(key, value, "catalog or full")
		return ""
	}
}

func (r *reader) decimal(key string, fallback float64) float64 {
	value, ok := os.LookupEnv(key)
	if !ok || value == "" {
		return fallback
	}
	parsed, err := strconv.ParseFloat(value, 64)
	// NaN и бесконечность прошли бы проверку потолка и отключили бы его сравнением
	if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
		r.record(key, value)
		return fallback
	}
	return parsed
}

func (r *reader) record(key, value string) {
	r.recordAs(key, value, "a number")
}

func (r *reader) recordAs(key, value, expected string) {
	if r.err == nil {
		r.err = fmt.Errorf("config: %s is not %s: %q", key, expected, value)
	}
}

func loadDotEnv(path string) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer func() { _ = file.Close() }()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, value)
		}
	}
}

// ViewSchema это схема витрины: первая в SEARCH_PATH, потому что именно её СУБД
// подставляет под неквалифицированные имена. Второй настройки нет, иначе валидатор
// и search_path могли бы разойтись.
func (c Config) ViewSchema() string {
	schema, _, _ := strings.Cut(c.SearchPath, ",")
	return strings.TrimSpace(schema)
}

// search_path подставляется в SET LOCAL, поэтому имя схемы проверяется посимвольно:
// список из окружения не должен добавлять инструкции.
func validSearchPath(path string) bool {
	for _, schema := range strings.Split(path, ",") {
		schema = strings.TrimSpace(schema)
		if schema == "" {
			return false
		}
		for index, symbol := range schema {
			switch {
			case symbol == '_' || symbol >= 'a' && symbol <= 'z':
			case symbol >= '0' && symbol <= '9' && index > 0:
			default:
				return false
			}
		}
	}
	return true
}
