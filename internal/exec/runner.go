// Пакет exec исполняет проверенный SQL под профилем исполнения: транзакция только
// на чтение, переключение роли, потолок времени и потолок строк.
package exec

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Result struct {
	Columns   []string
	Rows      [][]any
	Truncated bool
	Duration  time.Duration
}

type Options struct {
	Pool *pgxpool.Pool
	// Role профиль исполнения: роль, на которую переключается транзакция.
	Role    string
	Timeout time.Duration
	// LockTimeout не даёт запросу встать в очередь за блокировкой.
	LockTimeout time.Duration
	// WorkMemKB ограничивает сортировки и хеши: без него один ORDER BY по большой
	// таблице уводит работу на диск целиком.
	WorkMemKB int
	// SearchPath фиксируется явно: настройки роли после переключения не применяются.
	SearchPath string
	MaxRows    int
	MaxBytes   int
}

type Runner struct {
	pool        *pgxpool.Pool
	role        string
	timeout     time.Duration
	lockTimeout time.Duration
	workMemKB   int
	searchPath  string
	maxRows     int
	maxBytes    int
}

func New(options Options) (*Runner, error) {
	if options.Pool == nil {
		return nil, errors.New("exec: pool is nil")
	}
	if !validRole(options.Role) {
		return nil, fmt.Errorf("exec: role %q is not a role name", options.Role)
	}
	if options.MaxRows < 1 {
		return nil, errors.New("exec: MaxRows must be positive")
	}
	if options.MaxBytes < 1 {
		return nil, errors.New("exec: MaxBytes must be positive")
	}
	// предел уходит в SET LOCAL целыми миллисекундами: 0 в PostgreSQL означает
	// «без предела», поэтому всё, что короче миллисекунды, отвергается
	if options.Timeout < time.Millisecond {
		return nil, errors.New("exec: Timeout must be at least a millisecond")
	}
	if options.LockTimeout < time.Millisecond {
		return nil, errors.New("exec: LockTimeout must be at least a millisecond")
	}
	if options.WorkMemKB < 1 {
		return nil, errors.New("exec: WorkMemKB must be positive")
	}
	if options.SearchPath == "" {
		return nil, errors.New("exec: SearchPath is empty")
	}
	return &Runner{
		pool:        options.Pool,
		role:        options.Role,
		timeout:     options.Timeout,
		lockTimeout: options.LockTimeout,
		workMemKB:   options.WorkMemKB,
		searchPath:  options.SearchPath,
		maxRows:     options.MaxRows,
		maxBytes:    options.MaxBytes,
	}, nil
}

// Имя роли уходит в SET LOCAL ROLE без параметров, поэтому проверяется формой:
// буквы, цифры и подчёркивания. Подстановки извне сюда не попадают.
func validRole(name string) bool {
	if name == "" || name[0] >= '0' && name[0] <= '9' {
		return false
	}
	for _, symbol := range name {
		switch {
		case symbol == '_' || symbol >= 'a' && symbol <= 'z':
		case symbol >= '0' && symbol <= '9':
		default:
			return false
		}
	}
	return true
}

// Один SELECT под профилем раннера.
func (r *Runner) Query(ctx context.Context, query string) (Result, error) {
	return r.QueryArgs(ctx, query)
}

// То же с параметрами: значения уходят отдельно от текста запроса, поэтому
// фильтры витрины не могут стать частью SQL.
func (r *Runner) QueryArgs(ctx context.Context, query string, args ...any) (Result, error) {
	tx, err := r.begin(ctx)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	started := time.Now()
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return Result{}, fmt.Errorf("exec: query: %w", err)
	}
	defer rows.Close()

	fields := rows.FieldDescriptions()
	result := Result{Columns: make([]string, 0, len(fields))}
	for _, field := range fields {
		result.Columns = append(result.Columns, field.Name)
	}
	size := 0
	for rows.Next() {
		if len(result.Rows) == r.maxRows {
			result.Truncated = true
			break
		}
		values, err := rows.Values()
		if err != nil {
			return Result{}, fmt.Errorf("exec: values: %w", err)
		}
		row := rowBytes(values)
		// хотя бы одна строка возвращается всегда: иначе один большой текст даёт
		// пустой ответ вместо обрезанного
		if len(result.Rows) > 0 && size+row > r.maxBytes {
			result.Truncated = true
			break
		}
		size += row
		result.Rows = append(result.Rows, values)
	}
	if err := rows.Err(); err != nil {
		return Result{}, fmt.Errorf("exec: iterate: %w", err)
	}
	result.Duration = time.Since(started)
	return result, nil
}

// rowBytes считает вклад строки в ответ: потолок стоит на сериализованном виде,
// потому что именно он уходит в контекст модели.
func rowBytes(values []any) int {
	encoded, err := json.Marshal(values)
	if err != nil {
		return 0
	}
	return len(encoded)
}

// Короткая причина вместо ошибки СУБД, без текста запроса и деталей
// схемы: наружу уходит только класс ошибки. Отмена и истёкший срок живут в
// контексте, а не в коде ошибки, поэтому класс берётся из двух источников.
func Reason(ctx context.Context, err error) string {
	var pgError *pgconn.PgError
	if !errors.As(err, &pgError) {
		if kind := interruption(ctx, err); kind != "" {
			return kind
		}
		return "database unavailable"
	}
	// 57014 приходит и от statement_timeout, и от отмены: различает их контекст,
	// потому что текст сообщения локализуется, а состояние контекста — нет
	if pgError.Code == "57014" {
		if kind := interruption(ctx, err); kind != "" {
			return kind
		}
		return "statement timeout"
	}
	return sqlStateReason(pgError.Code)
}

// interruption отличает отмену и истёкший срок вызывающей стороны от недоступности
// СУБД. Срок вызывающей стороны и предел исполнения названы по-разному: это разные
// пределы, и по журналу должно быть видно, какой сработал.
func interruption(ctx context.Context, err error) string {
	switch {
	case errors.Is(err, context.Canceled),
		ctx != nil && errors.Is(ctx.Err(), context.Canceled):
		return "cancelled"
	case errors.Is(err, context.DeadlineExceeded),
		ctx != nil && errors.Is(ctx.Err(), context.DeadlineExceeded):
		return "timeout"
	}
	return ""
}

func sqlStateReason(code string) string {
	switch code {
	case "42501":
		return "permission denied"
	case "42P01":
		return "unknown table"
	case "42703":
		return "unknown column"
	case "42883":
		return "unknown function"
	case "22P02", "42804", "42846":
		return "type mismatch"
	}
	if len(code) >= 2 {
		switch code[:2] {
		case "22":
			return "invalid data"
		case "23":
			return "constraint violation"
		case "42":
			return "query rejected"
		}
	}
	return "query rejected"
}
