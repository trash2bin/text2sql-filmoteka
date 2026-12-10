package querytool

import (
	"testing"

	"safe-text2sql/internal/exec"
)

func TestOutsideBase(t *testing.T) {
	// план показывает то, что СУБД читает, а представления уже развёрнуты
	base := map[string]bool{
		"api.films":         true,
		"api.users":         true,
		"filmoteka.films":   true,
		"filmoteka.reviews": true,
		"filmoteka.users":   true,
	}

	cases := []struct {
		name string
		plan exec.Plan
		want string
	}{
		{"представление каталога", exec.Plan{Relations: []exec.Relation{{Schema: "api", Name: "films"}}}, ""},
		{"базовая таблица витрины", exec.Plan{Relations: []exec.Relation{{Schema: "filmoteka", Name: "films"}}}, ""},
		{
			"соединение витрины",
			exec.Plan{Relations: []exec.Relation{
				{Schema: "filmoteka", Name: "films"},
				{Schema: "filmoteka", Name: "reviews"},
			}},
			"",
		},
		{"таблица вне витрины", exec.Plan{Relations: []exec.Relation{{Schema: "audit", Name: "query_audit"}}}, "audit.query_audit"},
		{
			"одно из двух",
			exec.Plan{Relations: []exec.Relation{
				{Schema: "filmoteka", Name: "films"},
				{Schema: "access", Name: "expected_privilege"},
			}},
			"access.expected_privilege",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, found := outsideBase(base, testCase.plan)
			if testCase.want == "" {
				if found {
					t.Fatalf("ожидалось разрешение, получено %q", got)
				}
				return
			}
			if !found || got != testCase.want {
				t.Fatalf("получено %q (%v), ожидалось %q", got, found, testCase.want)
			}
		})
	}
}
