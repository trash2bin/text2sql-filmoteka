package sqlguard

import (
	"strings"

	pg_query "github.com/pganalyze/pg_query_go/v6"
)

// собирает видимые таблицы и их колонки. Подзапросы и CTE запрещены, поэтому
// область ровно одна.
func (g *Guard) collectScope(tree *pg_query.ParseResult) (map[string]map[string]bool, error) {
	scope := map[string]map[string]bool{}
	err := walk(tree.ProtoReflect(), func(node *pg_query.Node) error {
		rangeVar := node.GetRangeVar()
		if rangeVar == nil {
			return nil
		}
		if rangeVar.Catalogname != "" {
			return &Error{Kind: ErrRelation, Detail: rangeVar.Catalogname}
		}
		if rangeVar.Schemaname != "api" {
			return &Error{Kind: ErrRelation, Detail: rangeVar.Schemaname + "." + rangeVar.Relname}
		}
		found, ok := g.relations["api."+rangeVar.Relname]
		if !ok {
			return &Error{Kind: ErrRelation, Detail: "api." + rangeVar.Relname}
		}
		key := rangeVar.Relname
		if alias := rangeVar.Alias.GetAliasname(); alias != "" {
			key = alias
		}
		scope[key] = found
		return nil
	})
	return scope, err
}

// Проверяет каждый узел по закрытому списку и разрешает имена колонок и функций.
func (g *Guard) checkNodes(tree *pg_query.ParseResult, scope map[string]map[string]bool) error {
	visible := map[string]bool{}
	for _, columns := range scope {
		for column := range columns {
			visible[column] = true
		}
	}
	// Псевдоним выражения в списке выборки виден в ORDER BY и GROUP BY: PostgreSQL
	// разрешает обращаться к нему по имени, а выражение под ним уже проверено.
	err := walk(tree.ProtoReflect(), func(node *pg_query.Node) error {
		if target := node.GetResTarget(); target != nil && target.Name != "" {
			visible[target.Name] = true
		}
		return nil
	})
	if err != nil {
		return err
	}
	return walk(tree.ProtoReflect(), func(node *pg_query.Node) error {
		name := nodeName(node)
		if !allowedNodes[name] {
			return &Error{Kind: ErrNode, Detail: name}
		}
		switch {
		case node.GetColumnRef() != nil:
			return resolveColumn(node.GetColumnRef(), scope, visible)
		case node.GetFuncCall() != nil:
			return g.resolveFunction(node.GetFuncCall())
		case node.GetAExpr() != nil:
			return g.resolveOperator(node.GetAExpr())
		}
		return nil
	})
}

func resolveColumn(ref *pg_query.ColumnRef, scope map[string]map[string]bool, visible map[string]bool) error {
	parts := make([]string, 0, len(ref.Fields))
	star := false
	for _, field := range ref.Fields {
		switch {
		case field.GetString_() != nil:
			parts = append(parts, field.GetString_().Sval)
		case field.GetAStar() != nil:
			star = true
		default:
			return &Error{Kind: ErrColumn, Detail: "name part is not a string"}
		}
	}
	if star {
		return resolveStar(parts, scope)
	}
	name := strings.Join(parts, ".")
	switch len(parts) {
	case 1:
		if !visible[parts[0]] {
			return &Error{Kind: ErrColumn, Detail: name}
		}
	case 2:
		columns, ok := scope[parts[0]]
		if !ok || !columns[parts[1]] {
			return &Error{Kind: ErrColumn, Detail: name}
		}
	case 3:
		if parts[0] != "api" {
			return &Error{Kind: ErrColumn, Detail: name}
		}
		columns, ok := scope[parts[1]]
		if !ok || !columns[parts[2]] {
			return &Error{Kind: ErrColumn, Detail: name}
		}
	default:
		return &Error{Kind: ErrColumn, Detail: name}
	}
	return nil
}

// Звёздочка раскрывается в колонки представления, поэтому имя перед ней обязано
// быть в области FROM: иначе сверка колонок обходится через `чужое.*`.
func resolveStar(qualifier []string, scope map[string]map[string]bool) error {
	switch len(qualifier) {
	case 0:
		return nil
	case 1:
		if _, ok := scope[qualifier[0]]; !ok {
			return &Error{Kind: ErrColumn, Detail: qualifier[0] + ".*"}
		}
		return nil
	case 2:
		if _, ok := scope[qualifier[1]]; qualifier[0] == "api" && ok {
			return nil
		}
		return &Error{Kind: ErrColumn, Detail: strings.Join(qualifier, ".") + ".*"}
	default:
		return &Error{Kind: ErrColumn, Detail: strings.Join(qualifier, ".") + ".*"}
	}
}
