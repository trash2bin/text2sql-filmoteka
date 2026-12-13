// Команда server поднимает HTTP-интерфейс: вопрос на русском превращается в SQL,
// SQL проверяется и исполняется под ролью пользователя, каждый шаг пишется в журнал.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	sdk "github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/trash2bin/agentygo/llm"
	openaiadapter "github.com/trash2bin/agentygo/llm/openai"
	"github.com/trash2bin/agentygo/store"
	"github.com/trash2bin/agentygo/store/filestore"

	"github.com/jackc/pgx/v5/pgxpool"

	"safe-text2sql/internal/api"
	"safe-text2sql/internal/audit"
	"safe-text2sql/internal/catalog"
	"safe-text2sql/internal/config"
	"safe-text2sql/internal/dialogue"
	"safe-text2sql/internal/exec"
	"safe-text2sql/internal/guard"
	"safe-text2sql/internal/query"
	"safe-text2sql/internal/scripted"
	"safe-text2sql/internal/showcase"
	"safe-text2sql/internal/sqlguard"
)

// хранилище записей ядра: бюджеты, счётчики и записи сессий живут в памяти процесса
// или в файлах, разговоры и состояния сессий — в базе.
type records interface {
	store.PlanResolver
	store.SessionSink
	store.UsageSink
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	if err := run(logger); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	settings, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	agentPool, err := pgxpool.New(ctx, settings.AgentDSN)
	if err != nil {
		return err
	}
	defer agentPool.Close()
	if err := agentPool.Ping(ctx); err != nil {
		return err
	}

	adminPool, err := pgxpool.New(ctx, settings.AdminDSN)
	if err != nil {
		return err
	}
	defer adminPool.Close()
	if err := adminPool.Ping(ctx); err != nil {
		return err
	}

	schema, err := catalog.Load(ctx, agentPool, settings.ViewSchema())
	if err != nil {
		return err
	}
	logger.Info("catalog loaded", "api_relations", len(schema.Relations))

	sqlGuard, err := sqlguard.New(schema.Relations, sqlguard.DefaultFunctions, sqlguard.DefaultOperators, sqlguard.DefaultTypes, settings.MaxRows)
	if err != nil {
		return err
	}
	runner, err := exec.New(exec.Options{
		Pool:        agentPool,
		Role:        settings.AgentRole,
		Timeout:     settings.StatementLimit,
		LockTimeout: settings.LockTimeout,
		WorkMemKB:   settings.WorkMemKB,
		SearchPath:  settings.SearchPath,
		MaxRows:     settings.MaxRows,
		MaxBytes:    settings.MaxResultBytes,
	})
	if err != nil {
		return err
	}
	auditWriter, err := audit.New(adminPool)
	if err != nil {
		return err
	}
	inputGuard, err := guard.New(guard.Limits{MaxRunes: settings.QuestionMax})
	if err != nil {
		return err
	}

	memory, err := openStorage(settings)
	if err != nil {
		return err
	}
	dialogs, err := dialogue.New(adminPool, settings.DialogHistoryTokens)
	if err != nil {
		return err
	}
	logger.Info("dialogue store ready", "history_tokens", settings.DialogHistoryTokens)
	model, ready, err := modelClient(settings, memory, logger)
	if err != nil {
		return err
	}

	service, err := query.New(query.Options{
		Model:      model,
		Store:      dialogs,
		Plans:      memory,
		Sessions:   memory,
		Usage:      memory,
		Dialogs:    dialogs,
		Input:      inputGuard,
		Guard:      sqlGuard,
		Runner:     runner,
		Audit:      auditWriter,
		Catalog:    schema,
		Settings:   query.SettingsFrom(settings),
		ModelReady: ready,
		Logger:     logger,
	})
	if err != nil {
		return err
	}

	showcaseReader, err := showcase.New(runner)
	if err != nil {
		return err
	}

	server, err := api.New(api.Options{
		Service:  service,
		Runner:   runner,
		Audit:    auditWriter,
		Showcase: showcaseReader,
		Static:   settings.StaticDir,
		Logger:   logger,
	})
	if err != nil {
		return err
	}

	httpServer := &http.Server{
		Addr:              settings.Addr,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		// поток вопроса живёт до ответа пользователя на встречный вопрос, поэтому
		// предел держит query.Service, а не сервер
		WriteTimeout: 0,
		IdleTimeout:  60 * time.Second,
	}

	failure := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", settings.Addr, "static", settings.StaticDir)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			failure <- err
		}
	}()

	select {
	case err := <-failure:
		return err
	case <-ctx.Done():
	}

	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return httpServer.Shutdown(shutdown)
}

func openStorage(settings config.Config) (records, error) {
	budget, err := store.LoadDefaultBudget(settings.PlanConfig)
	if err != nil {
		return nil, err
	}
	if settings.LLM.Model != "" {
		budget.Model = settings.LLM.Model
		budget.ModelFallbacks = nil
	}
	if settings.StoreDir == "" {
		return store.NewMemory(budget), nil
	}
	return filestore.Open(filestore.Config{Root: settings.StoreDir, DefaultBudget: budget})
}

// собирает маршрутизатор ядра. Без ключа подставляется скриптовый клиент
// с готовым SQL: путь и отказы проверяются, а модель в прогоне не участвует.
func modelClient(settings config.Config, usage store.UsageSink, logger *slog.Logger) (llm.Client, bool, error) {
	registry, err := llm.LoadRegistry(settings.ModelsConfig)
	if err != nil {
		return nil, false, err
	}
	provider := settings.LLM.Provider
	if _, ok := registry.Providers[provider]; !ok {
		return nil, false, fmt.Errorf("query: provider %q is absent from %s", provider, settings.ModelsConfig)
	}
	if _, ok := registry.Models[settings.LLM.Model]; !ok && settings.LLM.Model != "" {
		// модель задана окружением и не объявлена в каталоге: считаем её
		// обычной моделью провайдера без собственных параметров
		registry.Models[settings.LLM.Model] = llm.ModelSpec{
			ID:           settings.LLM.Model,
			Provider:     provider,
			Capabilities: llm.Capabilities{Streaming: true, ToolCalling: true},
		}
	}

	clients := map[string]llm.Client{}

	if settings.LLM.ModelReady() && (settings.LLM.Script != "" || settings.LLM.StubSQL != "") {
		logger.Warn("model key is set, LLM_SCRIPT and LLM_STUB_SQL are ignored")
	}
	switch {
	case settings.LLM.ModelReady():
		// адрес провайдера задаётся настройкой: ядро знает адреса только своих
		// клиентов, а подставлять чужой адрес по имени провайдера нельзя
		if settings.LLM.BaseURL == "" {
			return nil, false, errors.New("query: LLM_BASE_URL is required when LLM_API_KEY is set")
		}
		client := sdk.NewClient(
			option.WithAPIKey(settings.LLM.APIKey),
			option.WithBaseURL(settings.LLM.BaseURL),
			option.WithMaxRetries(0),
			option.WithRequestTimeout(settings.LLM.Timeout),
		)
		adapter, err := openaiadapter.New(&client)
		if err != nil {
			return nil, false, err
		}
		clients[provider] = adapter
		logger.Info("model configured", "model", settings.LLM.Model, "base_url", settings.LLM.BaseURL)
	case settings.LLM.Script != "":
		script, err := scripted.Load(settings.LLM.Script)
		if err != nil {
			return nil, false, err
		}
		clients[provider] = scripted.NewPlayer(script)
		logger.Warn("model is replaced by a script", "script", settings.LLM.Script)
	case settings.LLM.StubSQL != "":
		clients[provider] = scripted.NewPlayer(scripted.SQLScript(settings.LLM.StubSQL))
		logger.Warn("model is replaced by fixed SQL", "stub_sql", settings.LLM.StubSQL)
	default:
		logger.Warn("model is not configured, every question will be refused")
		return nil, false, nil
	}

	router, err := llm.NewRouter(registry, clients, usage, nil, logger)
	if err != nil {
		return nil, false, err
	}
	return router, true, nil
}
