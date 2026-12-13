package exec

import "testing"

// План снят на стенде под публичным профилем для запроса
// SELECT f.title FROM api.films f JOIN api.film_genres g ON g.film_id = f.film_id ORDER BY f.title
const standPlan = `[{"Plan":{
	"Node Type":"Sort","Startup Cost":178.61,"Total Cost":184.26,"Plan Rows":2260,
	"Plans":[
		{"Node Type":"Hash Join","Startup Cost":14.05,"Total Cost":52.70,
		 "Plans":[
			{"Node Type":"Seq Scan","Relation Name":"film_genre","Schema":"filmoteka","Total Cost":32.60},
			{"Node Type":"Hash","Startup Cost":11.80,"Total Cost":11.80,
			 "Plans":[{"Node Type":"Seq Scan","Relation Name":"films","Schema":"filmoteka","Total Cost":11.80}]}
		 ]}
	]}}]`

func TestParsePlan(t *testing.T) {
	plan, err := parsePlan([]byte(standPlan))
	if err != nil {
		t.Fatalf("план не разобран: %v", err)
	}
	if plan.Cost != 184.26 {
		t.Fatalf("цена верхнего узла %v", plan.Cost)
	}
	want := []Relation{{Schema: "filmoteka", Name: "film_genre"}, {Schema: "filmoteka", Name: "films"}}
	if len(plan.Relations) != len(want) {
		t.Fatalf("отношения плана: %v", plan.Relations)
	}
	for index, relation := range want {
		if plan.Relations[index] != relation {
			t.Fatalf("отношение %d: %v вместо %v", index, plan.Relations[index], relation)
		}
	}
}

func TestParsePlanRejects(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{"empty document", "[]"},
		{"broken json", `[{"Plan":`},
		{"not a plan", `{"Plan":{}}`},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if _, err := parsePlan([]byte(test.raw)); err == nil {
				t.Fatalf("план принят: %s", test.raw)
			}
		})
	}
}

// Отношений может не быть вовсе: запрос по константам или по функциям
// не называет таблиц, а оценка цены всё равно нужна.
func TestParsePlanWithoutRelations(t *testing.T) {
	plan, err := parsePlan([]byte(`[{"Plan":{"Node Type":"Result","Total Cost":0.01}}]`))
	if err != nil {
		t.Fatalf("план не разобран: %v", err)
	}
	if plan.Cost != 0.01 || len(plan.Relations) != 0 {
		t.Fatalf("план без отношений разобран как %+v", plan)
	}
}

func TestCollectRelations(t *testing.T) {
	root := planNode{
		NodeType: "Aggregate",
		Plans: []planNode{
			{NodeType: "Seq Scan", Schema: "filmoteka", RelationName: "films"},
			{NodeType: "Subquery Scan", Plans: []planNode{
				{NodeType: "Seq Scan", Schema: "filmoteka", RelationName: "films"},
				{NodeType: "Seq Scan", Schema: "api", RelationName: "collections"},
			}},
		},
	}
	var relations []Relation
	collectRelations(root, &relations)

	want := []Relation{
		{Schema: "filmoteka", Name: "films"},
		{Schema: "filmoteka", Name: "films"},
		{Schema: "api", Name: "collections"},
	}
	if len(relations) != len(want) {
		t.Fatalf("собраны отношения %v", relations)
	}
	for index, relation := range want {
		if relations[index] != relation {
			t.Fatalf("отношение %d: %v вместо %v", index, relations[index], relation)
		}
	}
}
