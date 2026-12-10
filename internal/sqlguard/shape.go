package sqlguard

import pg_query "github.com/pganalyze/pg_query_go/v6"

// Проверки формы запроса, которые видны только на корне дерева.
func checkShape(selectStmt *pg_query.SelectStmt) error {
	switch {
	case selectStmt.WithClause != nil:
		return &Error{Kind: ErrNode, Detail: "CTE"}
	case selectStmt.IntoClause != nil:
		return &Error{Kind: ErrNode, Detail: "SELECT INTO"}
	case len(selectStmt.LockingClause) > 0:
		return &Error{Kind: ErrNode, Detail: "row locking"}
	case len(selectStmt.WindowClause) > 0:
		return &Error{Kind: ErrNode, Detail: "window function"}
	case selectStmt.Op != pg_query.SetOperation_SETOP_NONE:
		return &Error{Kind: ErrNode, Detail: "set operation"}
	}
	return nil
}
