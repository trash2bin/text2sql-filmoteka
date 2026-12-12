package sqlguard

import (
	"sort"
	"strconv"
	"strings"

	pg_query "github.com/pganalyze/pg_query_go/v6"
)

// Подсказка у отказа: без неё модель повторяет тот же рекурсивный запрос.
const recursiveHint = "recursive CTE is not allowed; use generate_series(a, b) with literal bounds"

// Разбирает блок запроса: собирает область видимости, проверяет узлы блока и
// возвращает имена колонок, которые блок отдаёт наружу.
func (g *Guard) analyzeBlock(stmt *pg_query.SelectStmt, outer scope) ([]string, error) {
	if stmt == nil {
		return nil, &Error{Kind: ErrNotSelect, Detail: "block is not SELECT"}
	}
	if err := checkBlockShape(stmt); err != nil {
		return nil, err
	}
	with, err := g.analyzeWith(stmt.WithClause, outer)
	if err != nil {
		return nil, err
	}
	visible := outer.push(frame{relations: with, fromWith: true})
	if stmt.Op != pg_query.SetOperation_SETOP_NONE {
		return g.analyzeSetOperation(stmt, visible)
	}
	from, err := g.analyzeFrom(stmt.FromClause, visible)
	if err != nil {
		return nil, err
	}
	block := visible.push(frame{relations: from})
	names, sortable := outputColumns(stmt, block, g.schema)
	block = block.withAliases(sortable)
	if err := g.checkBlockNodes(stmt, block); err != nil {
		return nil, err
	}
	return names, nil
}

// Ветви объединения не видят друг друга, а ORDER BY видит только имена колонок
// результата, которые PostgreSQL берёт из первой ветви.
func (g *Guard) analyzeSetOperation(stmt *pg_query.SelectStmt, visible scope) ([]string, error) {
	left, err := g.analyzeBlock(stmt.Larg, visible)
	if err != nil {
		return nil, err
	}
	if _, err := g.analyzeBlock(stmt.Rarg, visible); err != nil {
		return nil, err
	}
	block := visible.push(frame{aliases: toSet(left)})
	if err := g.checkBlockNodes(stmt, block); err != nil {
		return nil, err
	}
	return left, nil
}

// Тело CTE видит предыдущие CTE того же WITH и не видит себя, поэтому имя CTE
// добавляется в область только после разбора тела.
func (g *Guard) analyzeWith(clause *pg_query.WithClause, outer scope) (map[string]map[string]bool, error) {
	visible := map[string]map[string]bool{}
	if clause == nil {
		return visible, nil
	}
	if clause.Recursive {
		return nil, &Error{Kind: ErrNode, Detail: recursiveHint}
	}
	for _, item := range clause.Ctes {
		cte := item.GetCommonTableExpr()
		if cte == nil {
			return nil, &Error{Kind: ErrNode, Detail: "with entry is not a CTE"}
		}
		if cte.SearchClause != nil {
			return nil, &Error{Kind: ErrNode, Detail: recursiveHint + ": SEARCH"}
		}
		if cte.CycleClause != nil {
			return nil, &Error{Kind: ErrNode, Detail: recursiveHint + ": CYCLE"}
		}
		body := cte.Ctequery.GetSelectStmt()
		if body == nil {
			return nil, &Error{Kind: ErrNode, Detail: "CTE body is not SELECT: " + nodeName(cte.Ctequery)}
		}
		columns, err := g.analyzeBlock(body, outer.push(frame{relations: visible, fromWith: true}))
		if err != nil {
			return nil, err
		}
		if len(cte.Aliascolnames) > 0 {
			// PostgreSQL переименовывает только перечисленные колонки, остальные
			// сохраняют имя из списка выборки.
			names := aliasNames(cte.Aliascolnames)
			if len(names) < len(columns) {
				names = append(names, columns[len(names):]...)
			}
			columns = names
		}
		visible[cte.Ctename] = toSet(columns)
	}
	return visible, nil
}

// Собирает отношения блока. Подзапрос в FROM разбирается без кадра своего блока:
// LATERAL закрыт, поэтому корреляции там быть не может.
func (g *Guard) analyzeFrom(items []*pg_query.Node, outer scope) (map[string]map[string]bool, error) {
	relations := map[string]map[string]bool{}
	for _, item := range items {
		if err := g.collectFrom(item, outer, relations); err != nil {
			return nil, err
		}
	}
	return relations, nil
}

func (g *Guard) collectFrom(node *pg_query.Node, outer scope, relations map[string]map[string]bool) error {
	switch {
	case node.GetRangeVar() != nil:
		rangeVar := node.GetRangeVar()
		columns, err := g.resolveRangeVar(rangeVar, outer)
		if err != nil {
			return err
		}
		key := rangeVar.Relname
		if rangeVar.Alias.GetAliasname() != "" {
			key = rangeVar.Alias.Aliasname
		}
		if len(rangeVar.Alias.GetColnames()) > 0 {
			columns = toSet(aliasNames(rangeVar.Alias.Colnames))
		}
		return addRelation(relations, key, columns)
	case node.GetRangeSubselect() != nil:
		subselect := node.GetRangeSubselect()
		if subselect.Lateral {
			return &Error{Kind: ErrNode, Detail: "LATERAL"}
		}
		body := subselect.Subquery.GetSelectStmt()
		if body == nil {
			return &Error{Kind: ErrNode, Detail: "subquery in FROM is not SELECT: " + nodeName(subselect.Subquery)}
		}
		columns, err := g.analyzeBlock(body, outer)
		if err != nil {
			return err
		}
		if len(subselect.Alias.GetColnames()) > 0 {
			columns = aliasNames(subselect.Alias.Colnames)
		}
		return addRelation(relations, subselect.Alias.GetAliasname(), toSet(columns))
	case node.GetJoinExpr() != nil:
		join := node.GetJoinExpr()
		if err := g.collectFrom(join.Larg, outer, relations); err != nil {
			return err
		}
		if err := g.collectFrom(join.Rarg, outer, relations); err != nil {
			return err
		}
		// Псевдоним соединения по USING открывает только соединённые колонки, а
		// не все колонки сторон.
		alias := join.JoinUsingAlias.GetAliasname()
		if alias == "" {
			return nil
		}
		if len(join.UsingClause) == 0 {
			return &Error{Kind: ErrNode, Detail: "using alias without columns"}
		}
		columns := make([]string, 0, len(join.UsingClause))
		for _, item := range join.UsingClause {
			if item.GetString_() == nil {
				return &Error{Kind: ErrNode, Detail: "using column is not a string"}
			}
			columns = append(columns, item.GetString_().Sval)
		}
		return addRelation(relations, alias, toSet(columns))
	case node.GetRangeFunction() != nil:
		rangeFunction := node.GetRangeFunction()
		if rangeFunction.Lateral {
			return &Error{Kind: ErrNode, Detail: "LATERAL"}
		}
		columns := make([]string, 0, len(rangeFunction.Functions))
		for _, function := range rangeFunction.Functions {
			columns = append(columns, functionColumn(function))
		}
		if len(rangeFunction.Coldeflist) > 0 {
			columns = columns[:0]
			for _, item := range rangeFunction.Coldeflist {
				column := item.GetColumnDef()
				if column == nil {
					return &Error{Kind: ErrNode, Detail: "column definition is not a column"}
				}
				columns = append(columns, column.Colname)
			}
		}
		key := rangeFunction.Alias.GetAliasname()
		if len(rangeFunction.Alias.GetColnames()) > 0 {
			columns = aliasNames(rangeFunction.Alias.Colnames)
		} else if key != "" && len(rangeFunction.Coldeflist) == 0 && len(columns) == 1 {
			// PostgreSQL называет единственную колонку функции псевдонимом таблицы:
			// SELECT g FROM generate_series(1, 3) AS g работает, а g.generate_series нет
			columns = []string{key}
		}
		if rangeFunction.Ordinality {
			columns = append(columns, "ordinality")
		}
		return addRelation(relations, key, toSet(columns))
	default:
		return &Error{Kind: ErrNode, Detail: nodeName(node)}
	}
}

// Имя в области FROM обязано быть уникальным: иначе второе отношение молча
// затирает первое и проверка колонок идёт не по тому представлению.
func addRelation(relations map[string]map[string]bool, name string, columns map[string]bool) error {
	if name == "" {
		relations[name] = columns
		return nil
	}
	if _, exists := relations[name]; exists {
		return &Error{Kind: ErrRelation, Detail: name + " is specified more than once"}
	}
	relations[name] = columns
	return nil
}

// Имя отношения без схемы разрешается только как CTE: отношение обязано быть
// квалифицировано, иначе search_path решает, что читать.
func (g *Guard) resolveRangeVar(rangeVar *pg_query.RangeVar, outer scope) (map[string]bool, error) {
	if rangeVar.Catalogname != "" {
		return nil, &Error{Kind: ErrRelation, Detail: rangeVar.Catalogname}
	}
	if rangeVar.Schemaname == "" {
		if columns, ok := outer.cte(rangeVar.Relname); ok {
			return columns, nil
		}
		return nil, &Error{Kind: ErrRelation, Detail: rangeVar.Relname}
	}
	if rangeVar.Schemaname != g.schema {
		return nil, &Error{Kind: ErrRelation, Detail: rangeVar.Schemaname + "." + rangeVar.Relname}
	}
	found, ok := g.relations[g.schema+"."+rangeVar.Relname]
	if !ok {
		return nil, &Error{Kind: ErrRelation, Detail: g.schema + "." + rangeVar.Relname}
	}
	return found, nil
}

// Проверяет узлы одного блока. Обход останавливается на вложенном блоке: у того
// своя область видимости и свой проход.
func (g *Guard) checkBlockNodes(stmt *pg_query.SelectStmt, block scope) error {
	windows, err := declaredWindows(stmt)
	if err != nil {
		return err
	}
	return walkBlock(stmt.ProtoReflect(), func(node *pg_query.Node) error {
		name := nodeName(node)
		if !allowedNodes[name] {
			return &Error{Kind: ErrNode, Detail: name}
		}
		switch {
		case node.GetColumnRef() != nil:
			return resolveColumn(node.GetColumnRef(), block)
		case node.GetFuncCall() != nil:
			if err := checkWindowName(node.GetFuncCall().Over, windows); err != nil {
				return err
			}
			return g.resolveFunction(node.GetFuncCall())
		case node.GetAExpr() != nil:
			return g.resolveOperator(node.GetAExpr())
		case node.GetSortBy() != nil:
			return g.resolveSortOperator(node.GetSortBy())
		case node.GetSubLink() != nil:
			return g.analyzeSubLink(node.GetSubLink(), block)
		case node.GetRangeSubselect() != nil:
			if node.GetRangeSubselect().Lateral {
				return &Error{Kind: ErrNode, Detail: "LATERAL"}
			}
		case node.GetRangeFunction() != nil:
			if node.GetRangeFunction().Lateral {
				return &Error{Kind: ErrNode, Detail: "LATERAL"}
			}
		}
		return nil
	})
}

// Окно по имени ссылается на клаузу WINDOW того же блока, поэтому сначала
// собираются объявленные имена: WINDOW w AS (...), v AS (w) законен.
func declaredWindows(stmt *pg_query.SelectStmt) (map[string]bool, error) {
	names := map[string]bool{}
	definitions := make([]*pg_query.WindowDef, 0, len(stmt.WindowClause))
	for _, item := range stmt.WindowClause {
		definition := item.GetWindowDef()
		if definition == nil {
			return nil, &Error{Kind: ErrNode, Detail: "window is not a definition"}
		}
		if definition.Name == "" {
			return nil, &Error{Kind: ErrNode, Detail: "window has no name"}
		}
		if names[definition.Name] {
			return nil, &Error{Kind: ErrNode, Detail: "window is declared twice: " + definition.Name}
		}
		names[definition.Name] = true
		definitions = append(definitions, definition)
	}
	for _, definition := range definitions {
		if definition.Refname != "" && !names[definition.Refname] {
			return nil, &Error{Kind: ErrNode, Detail: "window is not declared: " + definition.Refname}
		}
	}
	return names, nil
}

func checkWindowName(over *pg_query.WindowDef, windows map[string]bool) error {
	if over == nil || over.Name == "" {
		return nil
	}
	if !windows[over.Name] {
		return &Error{Kind: ErrNode, Detail: "window is not declared: " + over.Name}
	}
	return nil
}

// Подзапрос в условии видит кадры своего блока: так работает корреляция.
func (g *Guard) analyzeSubLink(link *pg_query.SubLink, block scope) error {
	body := link.Subselect.GetSelectStmt()
	if body == nil {
		return &Error{Kind: ErrNode, Detail: "subquery is not SELECT: " + nodeName(link.Subselect)}
	}
	_, err := g.analyzeBlock(body, block)
	return err
}

// Имена колонок результата по порядку и множество имён, доступных в ORDER BY:
// псевдонимы целей и columnN списка VALUES. Имена, выведенные из выражения,
// в сортировку не попадают: PostgreSQL их не принимает, а из FROM они и так видны.
func outputColumns(stmt *pg_query.SelectStmt, block scope, viewSchema string) ([]string, map[string]bool) {
	if len(stmt.TargetList) == 0 && len(stmt.ValuesLists) > 0 {
		names := valuesNames(stmt.ValuesLists[0])
		return names, toSet(names)
	}
	names := make([]string, 0, len(stmt.TargetList))
	sortable := map[string]bool{}
	for _, item := range stmt.TargetList {
		target := item.GetResTarget()
		if target == nil {
			continue
		}
		if target.Name != "" {
			names = append(names, target.Name)
			sortable[target.Name] = true
			continue
		}
		names = append(names, expressionNames(target.Val, block, viewSchema)...)
	}
	return names, sortable
}

// У списка VALUES без имён колонок PostgreSQL называет их column1, column2 и далее.
func valuesNames(row *pg_query.Node) []string {
	list := row.GetList()
	if list == nil {
		return nil
	}
	names := make([]string, 0, len(list.Items))
	for index := range list.Items {
		names = append(names, "column"+strconv.Itoa(index+1))
	}
	return names
}

func expressionNames(value *pg_query.Node, block scope, viewSchema string) []string {
	switch {
	case value == nil:
		return nil
	case value.GetColumnRef() != nil:
		ref := value.GetColumnRef()
		if qualifier, star := starQualifier(ref); star {
			return starColumns(qualifier, block, viewSchema)
		}
		if name := lastField(ref); name != "" {
			return []string{name}
		}
	case value.GetFuncCall() != nil:
		if name := lastFunctionName(value.GetFuncCall()); name != "" {
			return []string{name}
		}
	case value.GetTypeCast() != nil:
		return expressionNames(value.GetTypeCast().Arg, block, viewSchema)
	}
	return []string{"?column?"}
}

func starQualifier(ref *pg_query.ColumnRef) ([]string, bool) {
	parts := make([]string, 0, len(ref.Fields))
	for _, field := range ref.Fields {
		if star := field.GetAStar(); star != nil {
			return parts, true
		}
		if name := field.GetString_(); name != nil {
			parts = append(parts, name.Sval)
		}
	}
	return nil, false
}

func starColumns(qualifier []string, block scope, viewSchema string) []string {
	switch len(qualifier) {
	case 0:
		return sortedColumns(block.visibleColumns())
	case 1:
		if columns, ok := block.relation(qualifier[0]); ok {
			return sortedColumns(columns)
		}
	case 2:
		if columns, ok := block.relation(qualifier[1]); ok && qualifier[0] == viewSchema {
			return sortedColumns(columns)
		}
	}
	return nil
}

func lastField(ref *pg_query.ColumnRef) string {
	if len(ref.Fields) == 0 {
		return ""
	}
	return ref.Fields[len(ref.Fields)-1].GetString_().GetSval()
}

func lastFunctionName(call *pg_query.FuncCall) string {
	if len(call.Funcname) == 0 {
		return ""
	}
	return strings.ToLower(call.Funcname[len(call.Funcname)-1].GetString_().GetSval())
}

func functionColumn(function *pg_query.Node) string {
	var name string
	_ = walk(function.ProtoReflect(), func(node *pg_query.Node) error {
		if call := node.GetFuncCall(); call != nil {
			name = lastFunctionName(call)
		}
		return nil
	})
	return name
}

func aliasNames(nodes []*pg_query.Node) []string {
	names := make([]string, 0, len(nodes))
	for _, node := range nodes {
		names = append(names, node.GetString_().GetSval())
	}
	return names
}

func toSet(names []string) map[string]bool {
	set := make(map[string]bool, len(names))
	for _, name := range names {
		set[name] = true
	}
	return set
}

func sortedColumns(columns map[string]bool) []string {
	names := make([]string, 0, len(columns))
	for name := range columns {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
