package sqlguard

import (
	"strings"

	pg_query "github.com/pganalyze/pg_query_go/v6"
)

// агрегаты и скалярные функции, которых достаточно для вопросов к фильмотеке
var DefaultFunctions = []string{
	"count", "sum", "avg", "min", "max",
	"round", "ceil", "floor", "abs",
	"coalesce", "nullif", "greatest", "least",
	"lower", "upper", "length", "char_length", "trim", "btrim",
	"date_trunc", "date_part", "extract", "to_char",
	"current_user_id",
}

// Схема в имени функции не расширяет список: pg_catalog для встроенных и api
// только для моста к текущему пользователю.
func allowedSchema(schema, name string) bool {
	return schema == "pg_catalog" || (schema == "api" && name == "current_user_id")
}

func (g *Guard) resolveFunction(call *pg_query.FuncCall) error {
	if call.Over != nil {
		return &Error{Kind: ErrNode, Detail: "window function"}
	}
	if call.AggFilter != nil {
		return &Error{Kind: ErrNode, Detail: "FILTER"}
	}
	parts := make([]string, 0, len(call.Funcname))
	for _, field := range call.Funcname {
		if field.GetString_() == nil {
			return &Error{Kind: ErrFunction, Detail: "name is not a string"}
		}
		parts = append(parts, strings.ToLower(field.GetString_().Sval))
	}
	name := ""
	switch len(parts) {
	case 1:
		name = parts[0]
	case 2:
		if !allowedSchema(parts[0], parts[1]) {
			return &Error{Kind: ErrFunction, Detail: strings.Join(parts, ".")}
		}
		name = parts[1]
	default:
		return &Error{Kind: ErrFunction, Detail: strings.Join(parts, ".")}
	}
	if !g.functions[name] {
		return &Error{Kind: ErrFunction, Detail: name}
	}
	return nil
}
