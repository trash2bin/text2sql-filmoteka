package query

import (
	"encoding/json"

	"github.com/trash2bin/agentygo/core"

	"safe-text2sql/internal/querytool"
)

const (
	// EventAnswer и EventError закрывают поток: это кадры приложения, остальные
	// приходят от ядра со своими Kind.
	EventAnswer = "answer"
	EventError  = "error"

	traceLimit = 64 << 10
)

// Кадр для интерфейса: тип плюс структурные поля, прозу фронт не разбирает.
type Event struct {
	Kind        string            `json:"kind"`
	SessionID   string            `json:"session_id,omitempty"`
	Text        string            `json:"text,omitempty"`
	ToolCallID  string            `json:"tool_call_id,omitempty"`
	ToolName    string            `json:"tool_name,omitempty"`
	Interaction *core.Interaction `json:"interaction,omitempty"`
	// Failure типизированная причина провала вызова тула: подпись делает интерфейс.
	Failure string `json:"failure,omitempty"`
	// Budget исчерпанный ресурс сессии рядом с текстом кадра.
	Budget *core.BudgetEvent `json:"budget,omitempty"`
	// WarningCode типизированная причина предупреждения.
	WarningCode string `json:"warning_code,omitempty"`
	// Admin стоит только в первом кадре: по нему интерфейс решает, рисовать ли
	// рассуждение, и второго запроса про глубину разбора не делает.
	Admin   bool               `json:"admin,omitempty"`
	Outcome *querytool.Outcome `json:"outcome,omitempty"`
	Answer  *Answer            `json:"answer,omitempty"`
	Error   string             `json:"error,omitempty"`
}

func eventFrom(event core.Event) Event {
	return Event{
		Kind:        string(event.Kind),
		Text:        event.Text,
		ToolCallID:  event.ToolCallID,
		ToolName:    event.ToolName,
		Interaction: event.Interaction,
		Failure:     string(event.Failure),
		Budget:      event.Budget,
		WarningCode: string(event.WarningCode),
	}
}

// outcomeOf читает исход вызова из вывода тула: ядро кладёт его в кадр завершения.
func outcomeOf(event core.Event) (querytool.Outcome, bool) {
	if len(event.Output) == 0 {
		return querytool.Outcome{}, false
	}
	var outcome querytool.Outcome
	if err := json.Unmarshal(event.Output, &outcome); err != nil {
		return querytool.Outcome{}, false
	}
	return outcome, true
}

// Копит кадры прогона для журнала. Хвост за пределом объёма отбрасывается:
// журнал диагностический, а не архив переписки.
type Trace struct {
	events    []Event
	size      int
	truncated bool
}

func (t *Trace) Add(event Event) {
	if t.truncated || event.Kind == string(core.EventThinking) {
		return
	}
	if t.coalesce(event) {
		return
	}
	encoded, err := json.Marshal(event)
	if err != nil {
		return
	}
	if t.size+len(encoded) > traceLimit {
		t.truncated = true
		return
	}
	t.size += len(encoded)
	t.events = append(t.events, event)
}

// Соседние фрагменты текста и аргументов склеиваются: в журнале нужен ход
// прогона, а не поток дельт по одному символу.
func (t *Trace) coalesce(event Event) bool {
	if len(t.events) == 0 {
		return false
	}
	if t.size+len(event.Text) > traceLimit {
		t.truncated = true
		return true
	}
	last := &t.events[len(t.events)-1]
	switch {
	case event.Kind == "text" && last.Kind == "text":
		last.Text += event.Text
	case event.Kind == "tool_args_delta" && last.Kind == "tool_args_delta" &&
		last.ToolCallID == event.ToolCallID:
		last.Text += event.Text
	default:
		return false
	}
	t.size += len(event.Text)
	return true
}

func (t *Trace) Bytes() []byte {
	if len(t.events) == 0 {
		return nil
	}
	encoded, err := json.Marshal(t.events)
	if err != nil {
		return nil
	}
	return encoded
}
