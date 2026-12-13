package query

// Answer это то, что видит интерфейс: живой прогон и запись из истории
// приходят одним видом.
type Answer struct {
	AuditID      int64    `json:"audit_id"`
	SessionID    string   `json:"session_id"`
	DialogID     string   `json:"dialog_id"`
	Decision     string   `json:"decision"`
	RefusalLayer string   `json:"refusal_layer"`
	Reason       string   `json:"reason"`
	SQL          string   `json:"sql"`
	RawSQL       string   `json:"raw_sql"`
	Text         string   `json:"text"`
	Columns      []string `json:"columns"`
	Rows         [][]any  `json:"rows"`
	RowCount     int      `json:"row_count"`
	Truncated    bool     `json:"truncated"`
	DurationMS   int      `json:"duration_ms"`
}

// Пустой набор приходит как nil: в JSON он станет null, а интерфейс ждёт список.
func normalise(answer Answer) Answer {
	if answer.Columns == nil {
		answer.Columns = []string{}
	}
	if answer.Rows == nil {
		answer.Rows = [][]any{}
	}
	return answer
}
