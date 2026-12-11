package sqlguard

import (
	pg_query "github.com/pganalyze/pg_query_go/v6"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Разрешённые узлы дерева. Всё остальное отклоняется, поэтому список закрытый.
var allowedNodes = map[string]bool{
	"select_stmt":       true,
	"range_var":         true,
	"res_target":        true,
	"column_ref":        true,
	"a_star":            true,
	"a_const":           true,
	"string":            true,
	"integer":           true,
	"float":             true,
	"boolean":           true,
	"func_call":         true,
	"a_expr":            true,
	"bool_expr":         true,
	"boolean_test":      true,
	"null_test":         true,
	"row_expr":          true,
	"sqlvalue_function": true,
	"type_cast":         true,
	"case_expr":         true,
	"case_when":         true,
	"coalesce_expr":     true,
	"nullif_expr":       true,
	"min_max_expr":      true,
	"list":              true,
	"sort_by":           true,
	"join_expr":         true,
	"alias":             true,
	"a_array_expr":      true,
	"range_subselect":   true,
	"range_function":    true,
	"sub_link":          true,
	"window_def":        true,
	"common_table_expr": true,
}

func nodeName(node *pg_query.Node) string {
	if node == nil {
		return ""
	}
	message := node.ProtoReflect()
	oneof := message.Descriptor().Oneofs().ByName("node")
	if oneof == nil {
		return ""
	}
	field := message.WhichOneof(oneof)
	if field == nil {
		return ""
	}
	return string(field.Name())
}

// Обходит один блок запроса и останавливается на вложенном: у того своя область
// видимости, поэтому вложенные блоки разбираются отдельным проходом.
func walkBlock(message protoreflect.Message, visit func(*pg_query.Node) error) error {
	return walkFields(message, visit, true)
}

func walkFields(message protoreflect.Message, visit func(*pg_query.Node) error, root bool) error {
	// Ветви объединения это отдельные SelectStmt, а не узлы: их разбирает свой
	// проход со своей областью видимости.
	if !root {
		if _, ok := message.Interface().(*pg_query.SelectStmt); ok {
			return nil
		}
	}
	if node, ok := message.Interface().(*pg_query.Node); ok {
		if node.GetSelectStmt() != nil {
			return visit(node)
		}
		// Пустой узел это заглушка парсера (например у DISTINCT без ON): полей у
		// него нет, проверять нечего.
		if nodeName(node) != "" {
			if err := visit(node); err != nil {
				return err
			}
		}
	}
	var failure error
	message.Range(func(field protoreflect.FieldDescriptor, value protoreflect.Value) bool {
		if field.Kind() != protoreflect.MessageKind {
			return true
		}
		if field.IsList() {
			list := value.List()
			for index := 0; index < list.Len(); index++ {
				if failure = walkFields(list.Get(index).Message(), visit, false); failure != nil {
					return false
				}
			}
			return true
		}
		failure = walkFields(value.Message(), visit, false)
		return failure == nil
	})
	return failure
}

// Обходит всё дерево через рефлексию протобафа: так ни один узел не проскочит
// мимо проверки, даже если появится в неожиданном поле.
func walk(message protoreflect.Message, visit func(*pg_query.Node) error) error {
	return walkMessage(message, func(message protoreflect.Message) error {
		if node, ok := message.Interface().(*pg_query.Node); ok {
			return visit(node)
		}
		return nil
	})
}

func walkMessage(message protoreflect.Message, visit func(protoreflect.Message) error) error {
	if err := visit(message); err != nil {
		return err
	}
	var failure error
	message.Range(func(field protoreflect.FieldDescriptor, value protoreflect.Value) bool {
		if field.Kind() != protoreflect.MessageKind {
			return true
		}
		if field.IsList() {
			list := value.List()
			for index := 0; index < list.Len(); index++ {
				if failure = walkMessage(list.Get(index).Message(), visit); failure != nil {
					return false
				}
			}
			return true
		}
		failure = walkMessage(value.Message(), visit)
		return failure == nil
	})
	return failure
}
