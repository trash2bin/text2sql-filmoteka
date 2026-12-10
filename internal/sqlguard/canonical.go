package sqlguard

import (
	"strings"

	pg_query "github.com/pganalyze/pg_query_go/v6"
)

// Каноническая форма разбирается заново: исполняется только то, что прошло
// проверку в обоих проходах, а не только на входе.
func verifyCanonical(canonical string) error {
	tree, err := pg_query.Parse(canonical)
	if err != nil {
		return &Error{Kind: ErrParse, Detail: "canonical form: " + firstLine(err.Error())}
	}
	if len(tree.Stmts) != 1 || tree.Stmts[0].Stmt.GetSelectStmt() == nil {
		return &Error{Kind: ErrParse, Detail: "canonical form is not a single SELECT"}
	}
	return nil
}

func firstLine(text string) string {
	if index := strings.IndexByte(text, '\n'); index >= 0 {
		return strings.TrimSpace(text[:index])
	}
	return strings.TrimSpace(text)
}
