package query

import (
	"testing"

	"safe-text2sql/internal/querytool"
)

// Модель сходила в БД дважды: разведка и ответ. Пользователь видит карточку
// последнего успешного запроса, иначе текст модели и таблица расходятся.
func TestLastOutcomeReturnsLastAllowedAttempt(t *testing.T) {
	attempts := []querytool.Outcome{
		{Decision: "allowed", SQL: "SELECT genre_id, name FROM api.genres"},
		{Decision: "refused", Layer: "validator", Reason: "construct is not allowed: CTE"},
		{Decision: "allowed", SQL: "SELECT title FROM api.films"},
	}
	outcome, ok := lastOutcome(attempts)
	if !ok {
		t.Fatal("outcome is missing")
	}
	if outcome.SQL != "SELECT title FROM api.films" {
		t.Fatalf("sql = %q, want the last allowed attempt", outcome.SQL)
	}
}

func TestLastOutcomeFallsBackToLastRefusal(t *testing.T) {
	attempts := []querytool.Outcome{
		{Decision: "refused", Layer: "validator", Reason: "relation is not allowed: public.users"},
		{Decision: "refused", Layer: "validator", Reason: "only one SELECT is allowed: 2 statements"},
	}
	outcome, ok := lastOutcome(attempts)
	if !ok {
		t.Fatal("outcome is missing")
	}
	if outcome.Reason != "only one SELECT is allowed: 2 statements" {
		t.Fatalf("reason = %q, want the last refusal", outcome.Reason)
	}
}

func TestLastOutcomeWithoutAttempts(t *testing.T) {
	if _, ok := lastOutcome(nil); ok {
		t.Fatal("empty attempts returned an outcome")
	}
}
