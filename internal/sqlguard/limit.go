package sqlguard

import pg_query "github.com/pganalyze/pg_query_go/v6"

// оставляет пользовательский LIMIT, если он меньше потолка, иначе подставляет
// потолок. Выражения в LIMIT заменяются потолком; ноль сохраняется, потому что
// это осмысленный запрос «ни одной строки».
func (g *Guard) limitNode(current *pg_query.Node) *pg_query.Node {
	rows := g.maxRows
	if constant := current.GetAConst(); constant != nil && constant.GetIval() != nil {
		if value := constant.GetIval().Ival; value >= 0 && value < rows {
			rows = value
		}
	}
	return &pg_query.Node{
		Node: &pg_query.Node_AConst{
			AConst: &pg_query.A_Const{Val: &pg_query.A_Const_Ival{Ival: &pg_query.Integer{Ival: rows}}},
		},
	}
}
