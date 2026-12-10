// Пакет exec исполняет проверенный SQL под ролью пользователя: транзакция только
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
	Pool    *pgxpool.Pool
	Timeout time.Duration
	MaxRows int
	// MaxBytes потолок сериализованного результата: он уходит в контекст модели.
	MaxBytes int
}

type Runner struct {
	pool     *pgxpool.Pool
	timeout  time.Duration
	maxRows  int
	maxBytes int
}

func New(options Options) (*Runner, error) {
	if options.Pool == nil {
		return nil, errors.New("exec: pool is nil")
	}
	if options.MaxRows < 1 {
		return nil, errors.New("exec: MaxRows must be positive")
	}
	if options.MaxBytes < 1 {
		return nil, errors.New("exec: MaxBytes must be positive")
	}
	if options.Timeout <= 0 {
		return nil, errors.New("exec: Timeout must be positive")
	}
	return &Runner{
		pool:     options.Pool,
		timeout:  options.Timeout,
		maxRows:  options.MaxRows,
		maxBytes: options.MaxBytes,
	}, nil
}

// Role имя роли, под которой исполняется запрос пользователя: имя кодирует номер,
// его разбирает api.current_user_id().
func Role(userID int) string {
	return fmt.Sprintf("viewer_%d", userID)
}

// Один SELECT. Роль задаётся номером пользователя: имя роли
// собирается из целого числа, поэтому подстановки извне сюда не попадают.
func (r *Runner) Query(ctx context.Context, userID int, query string) (Result, error) {
	tx, err := r.begin(ctx, userID)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	started := time.Now()
	rows, err := tx.Query(ctx, query)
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
// схемы: наружу уходит только класс ошибки.
func Reason(err error) string {
	var pgError *pgconn.PgError
	if !errors.As(err, &pgError) {
		if errors.Is(err, context.DeadlineExceeded) {
			return "timeout"
		}
		return "database unavailable"
	}
	switch pgError.Code {
	case "42501":
		return "permission denied"
	case "42P01":
		return "unknown table"
	case "42703":
		return "unknown column"
	case "42883":
		return "unknown function"
	case "57014":
		return "statement timeout"
	case "22P02", "42804", "42846":
		return "type mismatch"
	}
	if len(pgError.Code) >= 2 {
		switch pgError.Code[:2] {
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
