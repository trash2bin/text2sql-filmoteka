// Пакет querytool даёт ядру единственный тул модели: исполнение проверенного SQL
// под профилем, выбранным настройкой сервера. Провайдер создаётся на один вопрос.
package querytool

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/trash2bin/agentygo/tools"

	"safe-text2sql/internal/audit"
	"safe-text2sql/internal/exec"
	"safe-text2sql/internal/prompts"
	"safe-text2sql/internal/sqlguard"
)

const (
	Name = "run_read_query"
	// CallLimit сколько раз модель может обратиться к БД в одном вопросе.
	CallLimit = 3
)

type Input struct {
	SQL string `json:"sql" jsonschema:"description=Single PostgreSQL SELECT over api views,title=SQL"`
}

type Outcome struct {
	Decision   string   `json:"decision"`
	Layer      string   `json:"layer,omitempty"`
	Reason     string   `json:"reason,omitempty"`
	SQL        string   `json:"sql,omitempty"`
	RawSQL     string   `json:"raw_sql,omitempty"`
	Columns    []string `json:"columns,omitempty"`
	Rows       [][]any  `json:"rows,omitempty"`
	RowCount   int      `json:"row_count"`
	Truncated  bool     `json:"truncated,omitempty"`
	DurationMS int      `json:"duration_ms"`
}

// Frame отдаёт исход без строк и колонок: они приходят один раз в финальном ответе.
func (o Outcome) Frame() *Outcome {
	o.Rows = nil
	o.Columns = nil
	return &o
}

type Options struct {
	Guard  *sqlguard.Guard
	Runner *exec.Runner
	// MaxCost потолок оценки стоимости запроса по плану СУБД.
	MaxCost float64
	// Base отношения, до которых разворачиваются представления api: план показывает
	// базовые таблицы, а не представления.
	Base map[string]bool
	// Logger получает то, что не должно уходить модели: имя отношения из плана.
	Logger *slog.Logger
}

// Provider один тул исполнения запроса: описание и проверку аргументов держит реестр
// ядра, а исход попытки уходит модели и в поток событий кадром завершения вызова.
type Provider struct {
	tools.Provider

	logger  *slog.Logger
	guard   *sqlguard.Guard
	runner  *exec.Runner
	maxCost float64
	base    map[string]bool
}

func New(options Options) (*Provider, error) {
	if options.Guard == nil || options.Runner == nil {
		return nil, errors.New("querytool: guard and runner are required")
	}
	if options.MaxCost <= 0 {
		return nil, errors.New("querytool: MaxCost must be positive")
	}
	logger := options.Logger
	if logger == nil {
		logger = slog.Default()
	}
	// витрина может не читать ни одной таблицы: тогда сверка по плану отклоняет
	// любое отношение, и это безопасная сторона
	if len(options.Base) == 0 {
		logger.Warn("api views read no relations, every query plan will be refused")
	}
	provider := &Provider{
		logger:  logger,
		guard:   options.Guard,
		runner:  options.Runner,
		maxCost: options.MaxCost,
		base:    options.Base,
	}
	registry := tools.NewRegistry()
	err := tools.Register(registry, tools.Typed[Input, Outcome]{
		Name:              Name,
		Description:       prompts.ToolRunReadQuery(),
		CallLimit:         CallLimit,
		TimeoutMillis:     15_000,
		MaxArgumentsBytes: 8 << 10,
		Handler: func(ctx context.Context, _ string, input Input) (Outcome, error) {
			return provider.run(ctx, input.SQL), nil
		},
	})
	if err != nil {
		return nil, fmt.Errorf("querytool: register: %w", err)
	}
	provider.Provider = tools.NewProvider(registry)
	return provider, nil
}

var _ tools.ToolProvider = (*Provider)(nil)

func (p *Provider) run(ctx context.Context, raw string) Outcome {
	started := time.Now()
	outcome := Outcome{Decision: "refused", RawSQL: raw}
	canonical, err := p.guard.Check(raw)
	if err != nil {
		outcome.Layer = audit.LayerValidator
		outcome.Reason = err.Error()
		outcome.DurationMS = int(time.Since(started).Milliseconds())
		return outcome
	}
	outcome.SQL = canonical
	if layer, reason := p.inspect(ctx, canonical); reason != "" {
		outcome.Layer = layer
		outcome.Reason = reason
		outcome.DurationMS = int(time.Since(started).Milliseconds())
		return outcome
	}
	result, err := p.runner.Query(ctx, canonical)
	if err != nil {
		outcome.Layer = audit.LayerDatabase
		outcome.Reason = exec.Reason(ctx, err)
		outcome.DurationMS = int(time.Since(started).Milliseconds())
		return outcome
	}
	outcome.Decision = "allowed"
	outcome.Columns = result.Columns
	outcome.Rows = result.Rows
	outcome.RowCount = len(result.Rows)
	outcome.Truncated = result.Truncated
	outcome.DurationMS = int(time.Since(started).Milliseconds())
	return outcome
}
