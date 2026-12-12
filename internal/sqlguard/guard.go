// Пакет sqlguard проверяет SQL от модели и возвращает каноническую форму для
// исполнения; проверки разложены по файлам blocks, shape, nodes, scope, functions,
// limit.
package sqlguard

import (
	"errors"
	"fmt"
	"strings"

	pg_query "github.com/pganalyze/pg_query_go/v6"
)

type Guard struct {
	// schema это имя схемы витрины: выводится из ключей каталога, чтобы валидатор
	// не зависел от развёртывания.
	schema    string
	relations map[string]map[string]bool
	functions map[string]bool
	operators map[string]bool
	types     map[string]bool
	maxRows   int32
}

// Каталог приходит в виде {"api.films": ["film_id", "title"]}. Имя схемы витрины
// берётся из ключей: валидатор не знает, как называется витрина, и не должен.
func New(relations map[string][]string, functions, operators, types []string, maxRows int) (*Guard, error) {
	if maxRows < 1 {
		return nil, errors.New("sqlguard: maxRows must be positive")
	}
	guard := &Guard{
		relations: make(map[string]map[string]bool, len(relations)),
		functions: make(map[string]bool, len(functions)),
		operators: make(map[string]bool, len(operators)),
		types:     make(map[string]bool, len(types)),
		maxRows:   int32(maxRows),
	}
	for name, columns := range relations {
		viewSchema, _, found := strings.Cut(name, ".")
		if !found || viewSchema == "" {
			return nil, fmt.Errorf("sqlguard: relation %q is not qualified", name)
		}
		if guard.schema == "" {
			guard.schema = viewSchema
		}
		if viewSchema != guard.schema {
			return nil, fmt.Errorf("sqlguard: relation %q is outside schema %q", name, guard.schema)
		}
		if len(columns) == 0 {
			return nil, fmt.Errorf("sqlguard: relation %q has no columns", name)
		}
		known := make(map[string]bool, len(columns))
		for _, column := range columns {
			known[column] = true
		}
		guard.relations[name] = known
	}
	if len(guard.relations) == 0 {
		return nil, errors.New("sqlguard: catalog is empty")
	}
	for _, function := range functions {
		guard.functions[strings.ToLower(function)] = true
	}
	for _, operator := range operators {
		guard.operators[operator] = true
	}
	for _, name := range types {
		guard.types[strings.ToLower(name)] = true
	}
	return guard, nil
}

// На вход идёт текст от модели, на выходе канонический SQL или *Error с причиной отказа.
func (g *Guard) Check(raw string) (string, error) {
	tree, err := pg_query.Parse(raw)
	if err != nil {
		return "", &Error{Kind: ErrParse, Detail: firstLine(err.Error())}
	}
	if len(tree.Stmts) == 0 {
		return "", &Error{Kind: ErrParse, Detail: "empty query"}
	}
	if len(tree.Stmts) != 1 {
		return "", &Error{Kind: ErrNotSelect, Detail: fmt.Sprintf("%d statements", len(tree.Stmts))}
	}
	statement := tree.Stmts[0].Stmt
	selectStmt := statement.GetSelectStmt()
	if selectStmt == nil {
		return "", &Error{Kind: ErrNotSelect, Detail: nodeName(statement)}
	}
	// отношения и колонки раньше типов: причина отказа должна называть то, что
	// запрос пытался прочитать, а не приведение, которым он пользуется
	if _, err := g.analyzeBlock(selectStmt, scope{}); err != nil {
		return "", err
	}
	if err := g.checkTypes(tree); err != nil {
		return "", err
	}
	selectStmt.LimitCount = g.limitNode(selectStmt.LimitCount)
	selectStmt.LimitOption = pg_query.LimitOption_LIMIT_OPTION_COUNT

	canonical, err := pg_query.Deparse(tree)
	if err != nil {
		return "", &Error{Kind: ErrParse, Detail: "canonical form: " + firstLine(err.Error())}
	}
	canonical = strings.TrimSpace(canonical)
	if err := verifyCanonical(canonical); err != nil {
		return "", err
	}
	return canonical, nil
}
