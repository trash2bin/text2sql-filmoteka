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

// begin открывает транзакцию только на чтение под ролью пользователя и с пределом
// времени: этим пользуются и снятие плана, и исполнение.
func (r *Runner) begin(ctx context.Context, userID int) (pgx.Tx, error) {
	if userID < 1 {
		return nil, errors.New("exec: user id must be positive")
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("exec: begin: %w", err)
	}
	if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+Role(userID)); err != nil {
		_ = tx.Rollback(context.WithoutCancel(ctx))
		return nil, fmt.Errorf("exec: set role: %w", err)
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf("SET LOCAL statement_timeout = %d", r.timeout.Milliseconds())); err != nil {
		_ = tx.Rollback(context.WithoutCancel(ctx))
		return nil, fmt.Errorf("exec: set timeout: %w", err)
	}
	return tx, nil
}
