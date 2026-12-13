// Пакет stand собирает стенд для сквозных тестов: пулы, валидатор, раннер, журнал и
// сервис вопроса. Нужен, потому что копия этой сборки в тестах уже расходилась с
// сервером: тесты гоняли не тот набор пределов.
package stand

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/trash2bin/agentygo/llm"
	"github.com/trash2bin/agentygo/store"

	"safe-text2sql/internal/api"
	"safe-text2sql/internal/audit"
	"safe-text2sql/internal/catalog"
	"safe-text2sql/internal/config"
	"safe-text2sql/internal/exec"
	"safe-text2sql/internal/guard"
	"safe-text2sql/internal/query"
	"safe-text2sql/internal/showcase"
	"safe-text2sql/internal/sqlguard"
)

type Env struct {
	Settings config.Config
	Runner   *exec.Runner
	Audit    *audit.Writer
	Users    *catalog.Users
	Showcase *showcase.Reader
	Service  *query.Service
	Server   *api.Server
}

// poolConfig держит одно соединение: у ролей стенда предел соединений, и тест не
// должен занимать его целиком.
func poolConfig(t *testing.T, dsn string) *pgxpool.Config {
	t.Helper()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("pool config: %v", err)
	}
	config.MaxConns = 1
	return config
}

// Settings читает настройки и делает пути от корня модуля: тест работает в каталоге
// пакета, а конфиги лежат в корне.
func Settings(t *testing.T) config.Config {
	t.Helper()
	settings, err := config.Load()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	root := "../.."
	if !filepath.IsAbs(settings.PlanConfig) {
		settings.PlanConfig = filepath.Join(root, settings.PlanConfig)
	}
	if !filepath.IsAbs(settings.ModelsConfig) {
		settings.ModelsConfig = filepath.Join(root, settings.ModelsConfig)
	}
	return settings
}

func New(t *testing.T, settings config.Config, model llm.Client, ready bool) Env {
	t.Helper()
	ctx := context.Background()

	agentPool, err := pgxpool.NewWithConfig(ctx, poolConfig(t, settings.AgentDSN))
	if err != nil {
		t.Fatalf("agent pool: %v", err)
	}
	t.Cleanup(agentPool.Close)
	writerPool, err := pgxpool.NewWithConfig(ctx, poolConfig(t, settings.WriterDSN))
	if err != nil {
		t.Fatalf("writer pool: %v", err)
	}
	t.Cleanup(writerPool.Close)

	schema, err := catalog.Load(ctx, agentPool, settings.ViewSchema())
	if err != nil {
		t.Fatalf("catalog: %v", err)
	}
	sqlGuard, err := sqlguard.New(schema.Relations, sqlguard.DefaultFunctions,
		sqlguard.DefaultOperators, sqlguard.DefaultTypes, settings.MaxRows)
	if err != nil {
		t.Fatalf("guard: %v", err)
	}
	runner, err := exec.New(exec.Options{
		Pool:        agentPool,
		Timeout:     settings.StatementLimit,
		LockTimeout: settings.LockTimeout,
		WorkMemKB:   settings.WorkMemKB,
		SearchPath:  settings.SearchPath,
		MaxRows:     settings.MaxRows,
		MaxBytes:    settings.MaxResultBytes,
	})
	if err != nil {
		t.Fatalf("runner: %v", err)
	}
	auditWriter, err := audit.New(writerPool)
	if err != nil {
		t.Fatalf("audit: %v", err)
	}
	inputGuard, err := guard.New(guard.Limits{MaxRunes: settings.QuestionMax})
	if err != nil {
		t.Fatalf("input guard: %v", err)
	}
	budget, err := store.LoadDefaultBudget(settings.PlanConfig)
	if err != nil {
		t.Fatalf("budget: %v", err)
	}
	budget.Model = "scripted"
	memory := store.NewMemory(budget)

	service, err := query.New(query.Options{
		Model:      model,
		Store:      memory,
		Plans:      memory,
		Sessions:   memory,
		Usage:      memory,
		Dialogs:    memory,
		Input:      inputGuard,
		Guard:      sqlGuard,
		Runner:     runner,
		Audit:      auditWriter,
		Catalog:    schema,
		Settings:   query.SettingsFrom(settings),
		ModelReady: ready,
	})
	if err != nil {
		t.Fatalf("query service: %v", err)
	}
	users, err := catalog.NewUsers(agentPool)
	if err != nil {
		t.Fatalf("users: %v", err)
	}
	reader, err := showcase.New(runner)
	if err != nil {
		t.Fatalf("showcase: %v", err)
	}
	server, err := api.New(api.Options{
		Service:  service,
		Runner:   runner,
		Audit:    auditWriter,
		Users:    users,
		Showcase: reader,
		Static:   settings.StaticDir,
	})
	if err != nil {
		t.Fatalf("api: %v", err)
	}
	return Env{
		Settings: settings,
		Runner:   runner,
		Audit:    auditWriter,
		Users:    users,
		Showcase: reader,
		Service:  service,
		Server:   server,
	}
}

// прогоняет вопрос с ограничением по времени: зависший тест не должен держать стенд минуту.
func Ask(t *testing.T, service *query.Service, userID int, question string, emit func(query.Event)) query.Answer {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	answer, err := service.Ask(ctx, userID, question, emit)
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	return answer
}
