package querytool

import "testing"

// Кадр завершения вызова несёт исход без строк и колонок: строки придут один раз
// в финальном ответе.
func TestFrameStripsRows(t *testing.T) {
	outcome := Outcome{
		Decision: "allowed",
		SQL:      "SELECT title FROM api.films",
		Columns:  []string{"title"},
		Rows:     [][]any{{"Мастер и Маргарита"}},
		RowCount: 1,
	}
	frame := outcome.Frame()
	if frame.SQL != outcome.SQL || frame.RowCount != 1 {
		t.Fatalf("frame lost the outcome: %+v", frame)
	}
	if len(frame.Rows) != 0 || len(frame.Columns) != 0 {
		t.Fatalf("frame carries rows: %+v", frame)
	}
	if len(outcome.Rows) != 1 || len(outcome.Columns) != 1 {
		t.Fatal("frame stripped the original outcome")
	}
}
