package querytool

import "testing"

// Модель сходила в БД дважды: разведка и ответ. Пользователь видит карточку
// последнего успешного запроса, иначе текст модели и таблица расходятся.
func TestResultReturnsLastAllowedAttempt(t *testing.T) {
	provider := &Provider{}
	provider.remember(Outcome{Decision: "allowed", SQL: "SELECT genre_id, name FROM api.genres"})
	provider.remember(Outcome{Decision: "refused", Layer: "validator", Reason: "construct is not allowed: CTE"})
	provider.remember(Outcome{Decision: "allowed", SQL: "SELECT title FROM api.films"})

	outcome, ok := provider.Result()
	if !ok {
		t.Fatal("result is missing")
	}
	if outcome.SQL != "SELECT title FROM api.films" {
		t.Fatalf("sql = %q, want the last allowed attempt", outcome.SQL)
	}
}

func TestResultFallsBackToLastRefusal(t *testing.T) {
	provider := &Provider{}
	provider.remember(Outcome{Decision: "refused", Layer: "validator", Reason: "relation is not allowed: public.users"})
	provider.remember(Outcome{Decision: "refused", Layer: "validator", Reason: "only one SELECT is allowed: 2 statements"})

	outcome, ok := provider.Result()
	if !ok {
		t.Fatal("result is missing")
	}
	if outcome.Reason != "only one SELECT is allowed: 2 statements" {
		t.Fatalf("reason = %q, want the last refusal", outcome.Reason)
	}
}

func TestResultWithoutAttempts(t *testing.T) {
	provider := &Provider{}
	if _, ok := provider.Result(); ok {
		t.Fatal("empty provider returned a result")
	}
}
