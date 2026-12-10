package exec

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Relation отношение, которое СУБД собирается читать по плану.
type Relation struct {
	Schema string
	Name   string
}

// Plan оценка запроса: цена верхнего узла и все отношения плана.
type Plan struct {
	Cost      float64
	Relations []Relation
}

// planNode подмножество узла плана, которого достаточно для оценки и сверки.
type planNode struct {
	NodeType     string     `json:"Node Type"`
	Schema       string     `json:"Schema"`
	RelationName string     `json:"Relation Name"`
	TotalCost    float64    `json:"Total Cost"`
	Plans        []planNode `json:"Plans"`
}

// Explain снимает план в такой же транзакции, как исполнение: под ролью пользователя
// и с тем же пределом времени. Политики RLS меняют план, поэтому оценка под входной
// ролью была бы оценкой другого запроса. VERBOSE нужен ради схемы отношения: без него
// план называет только таблицу, а представление уже развёрнуто в базовую.
func (r *Runner) Explain(ctx context.Context, userID int, query string) (Plan, error) {
	tx, err := r.begin(ctx, userID)
	if err != nil {
		return Plan{}, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	var raw []byte
	if err := tx.QueryRow(ctx, "EXPLAIN (VERBOSE, FORMAT JSON) "+query).Scan(&raw); err != nil {
		return Plan{}, fmt.Errorf("exec: explain: %w", err)
	}
	return parsePlan(raw)
}

func parsePlan(raw []byte) (Plan, error) {
	var documents []struct {
		Plan planNode `json:"Plan"`
	}
	if err := json.Unmarshal(raw, &documents); err != nil {
		return Plan{}, fmt.Errorf("exec: decode plan: %w", err)
	}
	if len(documents) == 0 {
		return Plan{}, errors.New("exec: plan is empty")
	}
	root := documents[0].Plan
	plan := Plan{Cost: root.TotalCost}
	collectRelations(root, &plan.Relations)
	return plan, nil
}

func collectRelations(node planNode, relations *[]Relation) {
	if node.RelationName != "" {
		*relations = append(*relations, Relation{Schema: node.Schema, Name: node.RelationName})
	}
	for _, child := range node.Plans {
		collectRelations(child, relations)
	}
}

// открывает транзакцию только на чтение под ролью пользователя и выставляет
// пределы явно: после SET ROLE настройки роли не применяются, поэтому statement_timeout,
// lock_timeout, work_mem и search_path задаются здесь, temp_file_limit ставится на
// уровне базы: этот параметр суперпользовательский и в транзакции недоступен.
func (r *Runner) begin(ctx context.Context, userID int) (pgx.Tx, error) {
	if userID < 1 {
		return nil, errors.New("exec: user id must be positive")
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("exec: begin: %w", err)
	}
	for _, setting := range r.settings(userID) {
		if _, err := tx.Exec(ctx, setting); err != nil {
			_ = tx.Rollback(context.WithoutCancel(ctx))
			return nil, fmt.Errorf("exec: %s: %w", setting, err)
		}
	}
	return tx, nil
}

// Значения целые и из конфигурации, роль собирается из числа, поэтому подстановки
// извне в инструкции не попадают.
func (r *Runner) settings(userID int) []string {
	return []string{
		"SET LOCAL ROLE " + Role(userID),
		fmt.Sprintf("SET LOCAL statement_timeout = %d", r.timeout.Milliseconds()),
		fmt.Sprintf("SET LOCAL lock_timeout = %d", r.lockTimeout.Milliseconds()),
		fmt.Sprintf("SET LOCAL work_mem = %d", r.workMemKB),
		"SET LOCAL search_path = " + r.searchPath,
	}
}
