package catalog

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Представление разворачивается в те отношения, которые читает его определение.
const dependenciesQuery = `
SELECT vn.nspname, vc.relname, rn.nspname, rc.relname
FROM pg_rewrite r
JOIN pg_class vc ON vc.oid = r.ev_class
JOIN pg_namespace vn ON vn.oid = vc.relnamespace
JOIN pg_depend d ON d.classid = 'pg_rewrite'::regclass AND d.objid = r.oid
                AND d.refclassid = 'pg_class'::regclass
JOIN pg_class rc ON rc.oid = d.refobjid
JOIN pg_namespace rn ON rn.oid = rc.relnamespace
WHERE vn.nspname = 'api' AND vc.relkind = 'v' AND rc.oid <> vc.oid
ORDER BY vn.nspname, vc.relname, rn.nspname, rc.relname`

// loadBase разворачивает представления api до отношений, которые увидит план СУБД.
// Цепочка может идти через другие представления, поэтому обход до неподвижной точки.
func loadBase(ctx context.Context, pool *pgxpool.Pool) (map[string]bool, error) {
	rows, err := pool.Query(ctx, dependenciesQuery)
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
	if len(roots) == 0 {
		return nil, fmt.Errorf("catalog: api views read nothing")
	}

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
