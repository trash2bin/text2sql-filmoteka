// Пакет querytool даёт ядру единственный тул модели: исполнение проверенного SQL
// под ролью конкретного пользователя. Провайдер создаётся на один вопрос.
package querytool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/trash2bin/agentygo/core"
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

type Options struct {
	UserID int
	Guard  *sqlguard.Guard
	Runner *exec.Runner
	// MaxCost потолок оценки стоимости запроса по плану СУБД.
	MaxCost float64
	// Base отношения, до которых разворачиваются представления api: план показывает
	// базовые таблицы, а не представления.
	Base map[string]bool
	// Logger получает то, что не должно уходить модели: имя отношения из плана.
	Logger *slog.Logger
	// Observe получает исход каждой попытки: интерфейс показывает ход прогона,
	// а журнал сохраняет его для разбора.
	Observe func(Outcome)
}

type Provider struct {
	userID  int
	logger  *slog.Logger
	guard   *sqlguard.Guard
	runner  *exec.Runner
	maxCost float64
	base    map[string]bool
	observe func(Outcome)
	defs    []core.ToolDef

	mu       sync.Mutex
	attempts []Outcome
}

func New(options Options) (*Provider, error) {
	if options.UserID < 1 {
		return nil, errors.New("querytool: user id must be positive")
	}
	if options.Guard == nil || options.Runner == nil {
		return nil, errors.New("querytool: guard and runner are required")
	}
	if options.MaxCost <= 0 {
		return nil, errors.New("querytool: MaxCost must be positive")
	}

	schema, err := tools.SchemaOf[Input]()
	if err != nil {
		return nil, fmt.Errorf("querytool: build schema: %w", err)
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
	limit := CallLimit
	return &Provider{
		userID:  options.UserID,
		logger:  logger,
		guard:   options.Guard,
		runner:  options.Runner,
		maxCost: options.MaxCost,
		base:    options.Base,
		observe: options.Observe,
		defs: []core.ToolDef{{
			Name:              Name,
			Description:       prompts.ToolRunReadQuery(),
			InputSchema:       schema,
			CallLimit:         &limit,
			TimeoutMillis:     15_000,
			MaxArgumentsBytes: 8 << 10,
		}},
	}, nil
}

func (p *Provider) Discover(context.Context, []string) ([]core.ToolDef, error) {
	return p.defs, nil
}

func (p *Provider) Execute(ctx context.Context, name string, arguments json.RawMessage) (json.RawMessage, error) {
	if name != Name {
		return nil, fmt.Errorf("querytool: unknown tool %q", name)
	}
	var input Input
	if err := json.Unmarshal(arguments, &input); err != nil {
		return nil, fmt.Errorf("querytool: decode arguments: %w", err)
	}
	outcome := p.run(ctx, input.SQL)
	p.remember(outcome)
	if p.observe != nil {
		p.observe(outcome)
	}
	return json.Marshal(outcome)
}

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
	result, err := p.runner.Query(ctx, p.userID, canonical)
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

func (p *Provider) remember(outcome Outcome) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.attempts = append(p.attempts, outcome)
}

// Последний успешный запрос: на его результате модель строила ответ, и его
// строки пользователь видит в карточке. Если успеха не было, возвращается
// последний отказ с его слоем и причиной.
func (p *Provider) Result() (Outcome, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for index := len(p.attempts) - 1; index >= 0; index-- {
		if p.attempts[index].Decision == "allowed" {
			return p.attempts[index], true
		}
	}
	if len(p.attempts) > 0 {
		return p.attempts[len(p.attempts)-1], true
	}
	return Outcome{}, false
}
