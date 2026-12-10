// Пакет audit пишет журнал запросов отдельной ролью: только вставка и чтение.
package audit

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"safe-text2sql/internal/exec"
)

const (
	DecisionAllowed  = "allowed"
	DecisionAnswered = "answered"
	DecisionRefused  = "refused"
)

// Слои отказа: слой сохраняется в журнале и показывается в интерфейсе.
const (
	LayerGuard     = "guard"
	LayerModel     = "llm"
	LayerValidator = "validator"
	LayerDatabase  = "database"
)

type Entry struct {
	UserID       int
	Question     string
	Fingerprint  string
	Decision     string
	RefusalLayer string
	Reason       string
	DurationMS   int
	RowCount     int
	Trace        []byte
	Answer       []byte
}

type Record struct {
	AuditID      int64     `json:"audit_id"`
	CreatedAt    time.Time `json:"created_at"`
	UserID       int       `json:"user_id"`
	Question     string    `json:"question"`
	Decision     string    `json:"decision"`
	RefusalLayer string    `json:"refusal_layer"`
	Reason       string    `json:"reason"`
	RowCount     int       `json:"row_count"`
	DurationMS   int       `json:"duration_ms"`
}

// Stored это записанный прогон: ход событий и ответ, оба в JSON.
type Stored struct {
	Trace  []byte
	Answer []byte
}

type Writer struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) (*Writer, error) {
	if pool == nil {
		return nil, errors.New("audit: pool is nil")
	}
	return &Writer{pool: pool}, nil
}

func (w *Writer) Write(ctx context.Context, entry Entry) (int64, error) {
	var auditID int64
	err := w.pool.QueryRow(ctx, `
INSERT INTO audit.query_audit
    (db_role, user_id, query_text, query_fingerprint, decision, refusal_layer, reason, duration_ms, row_count, trace, answer)
VALUES (coalesce($1::name, current_user), $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING audit_id`,
		roleOf(entry.UserID), entry.UserID, entry.Question, entry.Fingerprint, entry.Decision,
		nullIfEmpty(entry.RefusalLayer), nullIfEmpty(entry.Reason),
		entry.DurationMS, entry.RowCount, nullIfEmptyBytes(entry.Trace), nullIfEmptyBytes(entry.Answer),
	).Scan(&auditID)
	if err != nil {
		return 0, fmt.Errorf("audit: write: %w", err)
	}
	return auditID, nil
}

// roleOf записывает роль исполнения, а не роль писателя: журнал должен говорить,
// от чьего имени шёл запрос. Вопрос без пользователя пишется ролью писателя.
func roleOf(userID int) any {
	if userID < 1 {
		return nil
	}
	return exec.Role(userID)
}

// Recent отдаёт журнал по убыванию номера; userID больше нуля ограничивает
// выборку одним пользователем.
func (w *Writer) Recent(ctx context.Context, limit, userID int) ([]Record, error) {
	if limit < 1 || limit > 200 {
		limit = 50
	}
	rows, err := w.pool.Query(ctx, `
SELECT audit_id, created_at, coalesce(user_id, 0), query_text, decision,
       coalesce(refusal_layer, ''), coalesce(reason, ''), coalesce(row_count, 0), coalesce(duration_ms, 0)
FROM audit.query_audit
WHERE $2 <= 0 OR user_id = $2
ORDER BY audit_id DESC
LIMIT $1`, limit, userID)
	if err != nil {
		return nil, fmt.Errorf("audit: recent: %w", err)
	}
	defer rows.Close()

	records := make([]Record, 0, limit)
	for rows.Next() {
		var record Record
		if err := rows.Scan(&record.AuditID, &record.CreatedAt, &record.UserID, &record.Question,
			&record.Decision, &record.RefusalLayer, &record.Reason, &record.RowCount, &record.DurationMS); err != nil {
			return nil, fmt.Errorf("audit: scan: %w", err)
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("audit: iterate: %w", err)
	}
	return records, nil
}

// Run отдаёт записанный прогон: ход событий и ответ целиком.
func (w *Writer) Run(ctx context.Context, auditID int64) (Stored, error) {
	var stored Stored
	err := w.pool.QueryRow(ctx, `
SELECT trace, answer FROM audit.query_audit WHERE audit_id = $1`, auditID).Scan(&stored.Trace, &stored.Answer)
	if err != nil {
		return Stored{}, fmt.Errorf("audit: run: %w", err)
	}
	return stored, nil
}

func nullIfEmptyBytes(value []byte) any {
	if len(value) == 0 {
		return nil
	}
	return value
}

func nullIfEmpty(value string) any {
	if value == "" {
		return nil
	}
	return value
}
