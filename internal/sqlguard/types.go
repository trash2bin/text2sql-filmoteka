package sqlguard

import (
	"strings"

	pg_query "github.com/pganalyze/pg_query_go/v6"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Типы, к которым разрешено приводить. Семейства reg* здесь нет: приведение к
// этим типам переводит имя в идентификатор каталога и обратно, то есть служит
// оракулом на метаданные.
var DefaultTypes = []string{
	"bool", "int2", "int4", "int8",
	"numeric", "float4", "float8",
	"text", "varchar", "bpchar", "char",
	"date", "time", "timetz", "timestamp", "timestamptz", "interval",
}

// TypeName не встречается как *pg_query.Node: в протобафе это отдельное поле
// TypeCast.type_name, поэтому общий обход по узлам до него не доходит и нужен
// собственный проход по сообщениям.
func (g *Guard) checkTypes(tree *pg_query.ParseResult) error {
	return walkMessage(tree.ProtoReflect(), func(message protoreflect.Message) error {
		typeName, ok := message.Interface().(*pg_query.TypeName)
		if !ok {
			return nil
		}
		return g.resolveType(typeName)
	})
}

func (g *Guard) resolveType(typeName *pg_query.TypeName) error {
	parts := make([]string, 0, len(typeName.Names))
	for _, name := range typeName.Names {
		field := name.GetString_()
		if field == nil {
			return &Error{Kind: ErrType, Detail: "name is not a string"}
		}
		parts = append(parts, strings.ToLower(field.Sval))
	}
	if len(parts) == 2 && parts[0] == "pg_catalog" {
		parts = parts[1:]
	}
	if len(parts) != 1 {
		return &Error{Kind: ErrType, Detail: strings.Join(parts, ".")}
	}
	if !g.types[parts[0]] {
		return &Error{Kind: ErrType, Detail: parts[0]}
	}
	return nil
}
