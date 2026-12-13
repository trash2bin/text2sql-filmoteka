package query_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/trash2bin/agentygo/core"

	"safe-text2sql/internal/query"
)

// Глубина разбора едет в первом кадре: интерфейсу не нужно спрашивать сервер
// вторым запросом.
func TestSessionFrameDepth(t *testing.T) {
	deep, err := json.Marshal(query.Event{Kind: "session", Admin: true})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(deep), `"admin":true`) {
		t.Fatalf("включённый режим не попал в кадр: %s", deep)
	}
	plain, err := json.Marshal(query.Event{Kind: "session"})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(plain), "admin") {
		t.Fatalf("выключенный режим что-то объявил: %s", plain)
	}
}

// Рассуждение остаётся вне журнала при любом режиме: журнал ограничен по объёму и
// читается ради решений, а не ради переписки с моделью.
func TestThinkingStaysOutOfTrace(t *testing.T) {
	trace := &query.Trace{}
	trace.Add(query.Event{Kind: string(core.EventThinking), Text: "подумал"})
	trace.Add(query.Event{Kind: "text", Text: "ответ"})

	encoded := string(trace.Bytes())
	if strings.Contains(encoded, "подумал") {
		t.Fatalf("рассуждение попало в журнал: %s", encoded)
	}
	if !strings.Contains(encoded, "ответ") {
		t.Fatalf("текст модели потерялся: %s", encoded)
	}
}
