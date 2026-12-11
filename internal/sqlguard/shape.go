package sqlguard

import pg_query "github.com/pganalyze/pg_query_go/v6"

// Проверки формы, которые действуют на каждый блок запроса, а не только на корень.
func checkBlockShape(stmt *pg_query.SelectStmt) error {
	switch {
	case stmt.IntoClause != nil:
		return &Error{Kind: ErrNode, Detail: "SELECT INTO"}
	case len(stmt.LockingClause) > 0:
		return &Error{Kind: ErrNode, Detail: "row locking"}
	}
	return nil
}
