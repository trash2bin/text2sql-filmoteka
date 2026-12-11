package sqlguard

import (
	"fmt"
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
	// парсер переписывает в эти вызовы AT TIME ZONE, LIKE ... ESCAPE и SIMILAR TO
	"timezone", "like_escape", "similar_to_escape",
	"current_user_id",
	"generate_series",
	"row_number", "rank", "dense_rank", "percent_rank", "cume_dist", "ntile",
	"lag", "lead", "first_value", "last_value", "nth_value",
}

// Схема в имени функции не расширяет список: pg_catalog для встроенных и api
// только для моста к текущему пользователю.
func allowedSchema(schema, name string) bool {
	return schema == "pg_catalog" || (schema == "api" && name == "current_user_id")
}

// Оконная функция это тот же вызов с OVER: окно проверяется обходом блока, потому
// что WindowDef это отдельное сообщение протобафа, а не узел дерева.
func (g *Guard) resolveFunction(call *pg_query.FuncCall) error {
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
	if name == "generate_series" {
		return g.resolveSeries(call)
	}
	return nil
}

// Ряд значений единственная функция набора с точной оценкой строк, поэтому её
// границы обязаны быть литералами: иначе число строк неизвестно и потолок
// стоимости плана перестаёт работать.
func (g *Guard) resolveSeries(call *pg_query.FuncCall) error {
	if len(call.Args) < 2 || len(call.Args) > 3 {
		return &Error{Kind: ErrFunction, Detail: "generate_series: two or three arguments required"}
	}
	bounds := make([]int64, 0, 2)
	for _, argument := range call.Args[:2] {
		constant := argument.GetAConst()
		if constant == nil || constant.GetIval() == nil {
			return &Error{Kind: ErrFunction, Detail: "generate_series: bounds must be integer literals"}
		}
		bounds = append(bounds, int64(constant.GetIval().Ival))
	}
	if len(call.Args) == 3 {
		step := call.Args[2].GetAConst()
		if step == nil || step.GetIval() == nil || step.GetIval().Ival == 0 {
			return &Error{Kind: ErrFunction, Detail: "generate_series: step must be a non-zero integer literal"}
		}
	}
	span := bounds[1] - bounds[0]
	if span < 0 {
		span = -span
	}
	if span >= int64(g.maxRows) {
		return &Error{
			Kind:   ErrFunction,
			Detail: fmt.Sprintf("generate_series: %d values exceed the limit of %d", span+1, g.maxRows),
		}
	}
	return nil
}
