package sqlguard

import (
	"strings"

	pg_query "github.com/pganalyze/pg_query_go/v6"
)

// Операторы, которые разрешены в A_Expr: сравнения, арифметика, конкатенация и
// регулярные выражения. Форма OPERATOR(схема.имя) отклоняется всегда, потому что
// за оператором стоит функция, а схему приложение не контролирует.
var DefaultOperators = []string{
	"=", "<>", "<", "<=", ">", ">=",
	"+", "-", "*", "/", "%", "^",
	"||",
	"~", "!~", "~*", "!~*",
}

// Оператор ищется по символу, а не по функции из каталога: список статический и
// не зависит от search_path. LIKE, BETWEEN, IN и IS DISTINCT FROM приходят
// отдельными видами A_Expr и разрешены как конструкции SQL.
func (g *Guard) resolveOperator(expr *pg_query.A_Expr) error {
	switch expr.Kind {
	case pg_query.A_Expr_Kind_AEXPR_OP,
		pg_query.A_Expr_Kind_AEXPR_OP_ANY,
		pg_query.A_Expr_Kind_AEXPR_OP_ALL:
	default:
		return nil
	}
	return g.checkOperatorName(expr.Name)
}

// Оператор сортировки ORDER BY ... USING op тоже зовёт функцию, поэтому идёт по тому
// же списку, что и операторы выражений.
func (g *Guard) resolveSortOperator(sortBy *pg_query.SortBy) error {
	if len(sortBy.UseOp) == 0 {
		return nil
	}
	return g.checkOperatorName(sortBy.UseOp)
}

func (g *Guard) checkOperatorName(name []*pg_query.Node) error {
	if len(name) != 1 {
		return &Error{Kind: ErrOperator, Detail: operatorName(name)}
	}
	symbol := name[0].GetString_()
	if symbol == nil {
		return &Error{Kind: ErrOperator, Detail: "name is not a string"}
	}
	if !g.operators[strings.ToLower(symbol.Sval)] {
		return &Error{Kind: ErrOperator, Detail: symbol.Sval}
	}
	return nil
}

func operatorName(name []*pg_query.Node) string {
	parts := make([]string, 0, len(name))
	for _, field := range name {
		if symbol := field.GetString_(); symbol != nil {
			parts = append(parts, symbol.Sval)
		}
	}
	return strings.Join(parts, ".")
}
