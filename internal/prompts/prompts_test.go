package prompts_test

import (
	"strings"
	"testing"

	"safe-text2sql/internal/prompts"
	"safe-text2sql/internal/sqlguard"
)

const schema = "schema api\n  view films(film_id, title, release_year)\n"

func guard(t *testing.T) *sqlguard.Guard {
	t.Helper()
	built, err := sqlguard.New(
		map[string][]string{"api.films": {"film_id", "title", "release_year"}},
		sqlguard.DefaultFunctions, sqlguard.DefaultOperators, sqlguard.DefaultTypes, 100)
	if err != nil {
		t.Fatalf("guard: %v", err)
	}
	return built
}

// Стартовый текст обещает конструкции, которые валидатор пропускает. Если правка
// валидатора меняет вердикт, падает либо ожидание, либо упоминание в тексте.
func TestSystemPromptMatchesGuard(t *testing.T) {
	text := prompts.System(prompts.SystemData{Schema: schema, MaxRows: 100})
	cases := []struct {
		name    string
		sql     string
		allowed bool
		mention string
	}{
		{"CTE", "WITH t AS (SELECT film_id FROM api.films) SELECT film_id FROM t", true, "CTEs without RECURSIVE"},
		{"окно", "SELECT row_number() OVER (ORDER BY title) FROM api.films", true, "window functions"},
		{"объединение", "SELECT title FROM api.films UNION SELECT title FROM api.films", true, "UNION"},
		{"подзапрос", "SELECT title FROM api.films WHERE film_id IN (SELECT film_id FROM api.films)", true, "subqueries"},
		{"рекурсия", "WITH RECURSIVE t(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM t) SELECT n FROM t", false, "CTEs without RECURSIVE"},
		{"LATERAL", "SELECT title FROM api.films f, LATERAL (SELECT f.film_id) x", false, ""},
	}
	checked := guard(t)
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := checked.Check(testCase.sql)
			if allowed := err == nil; allowed != testCase.allowed {
				t.Fatalf("валидатор разошёлся с текстом: allowed=%v, ошибка %v", allowed, err)
			}
			if testCase.mention != "" && !strings.Contains(text, testCase.mention) {
				t.Fatalf("в стартовом тексте нет обещания %q", testCase.mention)
			}
		})
	}
}

// Нулевое значение оставляет правила: новое место вызова не должно выключать их молча.
func TestRulesStayOnByDefault(t *testing.T) {
	text := prompts.System(prompts.SystemData{Schema: schema, MaxRows: 100})
	if !strings.Contains(text, "One SELECT statement") || !strings.Contains(text, "window functions") {
		t.Fatalf("правила выключились без явного требования:\n%s", text)
	}
}

func TestRulesCanBeTurnedOff(t *testing.T) {
	text := prompts.System(prompts.SystemData{Schema: schema, MaxRows: 100, NoRules: true})
	if !strings.Contains(text, "schema api") || !strings.Contains(text, "run_read_query") {
		t.Fatalf("без правил должны остаться схема и тул:\n%s", text)
	}
	for _, rule := range []string{"One SELECT statement", "window functions", "api.current_user_id"} {
		if strings.Contains(text, rule) {
			t.Fatalf("правило %q осталось в тексте без правил", rule)
		}
	}
}
