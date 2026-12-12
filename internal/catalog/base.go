package catalog

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed queries/dependencies.sql
var dependenciesQuery string

// loadBase разворачивает представления api до отношений, которые увидит план СУБД.
// Цепочка может идти через другие представления, поэтому обход до неподвижной точки.
func loadBase(ctx context.Context, pool *pgxpool.Pool, viewSchema string) (map[string]bool, error) {
	rows, err := pool.Query(ctx, dependenciesQuery, viewSchema)
	if err != nil {
		return nil, fmt.Errorf("catalog: dependencies: %w", err)
	}
	defer rows.Close()

	edges := map[string][]string{}
	roots := make([]string, 0, 16)
	seen := map[string]bool{}
	for rows.Next() {
		var viewSchema, viewName, refSchema, refName string
		if err := rows.Scan(&viewSchema, &viewName, &refSchema, &refName); err != nil {
			return nil, fmt.Errorf("catalog: scan dependency: %w", err)
		}
		view := viewSchema + "." + viewName
		edges[view] = append(edges[view], refSchema+"."+refName)
		if !seen[view] {
			seen[view] = true
			roots = append(roots, view)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("catalog: iterate dependencies: %w", err)
	}

	// Витрина может состоять из представлений без таблиц: тогда плану нечего
	// сверять, а валидатор работает по Relations.
	base := make(map[string]bool, len(roots))
	stack := append([]string(nil), roots...)
	for len(stack) > 0 {
		relation := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if base[relation] {
			continue
		}
		base[relation] = true
		stack = append(stack, edges[relation]...)
	}
	return base, nil
}
