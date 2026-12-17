package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/trash2bin/agentygo/core"
	"github.com/trash2bin/agentygo/llm"

	"safe-text2sql/internal/query"
	"safe-text2sql/internal/stand"
)

func askUserModel(t *testing.T) llm.Client {
	t.Helper()
	arguments, err := json.Marshal(map[string]any{
		"title": "Уточнение",
		"choices": []map[string]any{{
			"id":    "scope",
			"title": "Чьи отзывы показать?",
			"options": []map[string]string{
				{"id": "own", "label": "только мои"},
				{"id": "all", "label": "все"},
			},
		}},
	})
	if err != nil {
		t.Fatalf("arguments: %v", err)
	}
	return &llm.ScriptedClient{Responses: []llm.Response{
		{Message: core.Message{Role: core.RoleAssistant, Parts: []core.Part{{
			Kind:     "tool_call",
			ToolCall: &core.ToolCall{ID: "ask-1", Name: "ask_user", Arguments: arguments},
		}}}},
		{Message: core.Message{Role: core.RoleAssistant, Parts: []core.Part{{
			Kind: "text",
			Text: "готово",
		}}}},
	}}
}

// Дверь ответа различает форму ответа и не ждущую сессию: пустой ответ это 400,
// чужой разговор 409, законный отказ продолжает прогон и получает 202.
func TestReplyDoor(t *testing.T) {
	if os.Getenv("REQUIRE_STAND") != "1" && os.Getenv("DATABASE_AGENT_DSN") == "" {
		t.Skip("DATABASE_AGENT_DSN is empty")
	}
	settings := stand.Settings(t)
	env := stand.New(t, settings, askUserModel(t), true)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	dialogID, err := env.Service.Dialogue(ctx, "")
	if err != nil {
		t.Fatalf("dialogue: %v", err)
	}
	asked := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		_, err := env.Service.Ask(ctx, dialogID, "покажи отзывы", func(event query.Event) {
			if event.Kind == string(core.EventInteraction) {
				select {
				case asked <- event.SessionID:
				default:
				}
			}
		})
		done <- err
	}()

	var sessionID string
	select {
	case sessionID = <-asked:
	case <-time.After(20 * time.Second):
		t.Fatal("no interaction event")
	}

	handler := env.Server.Handler()
	reply := func(dialog, body string) int {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, "/api/sessions/"+sessionID+"/reply", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.AddCookie(&http.Cookie{Name: "dialog", Value: dialog})
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder.Code
	}

	if code := reply("чужой-разговор", `{"answers":[{"question_id":"scope","values":["own"]}]}`); code != http.StatusConflict {
		t.Fatalf("чужой разговор: код %d, want 409", code)
	}
	if code := reply(dialogID, `{}`); code != http.StatusBadRequest {
		t.Fatalf("пустой ответ: код %d, want 400", code)
	}
	if code := reply(dialogID, `{"declined":true}`); code != http.StatusAccepted {
		t.Fatalf("отказ: код %d, want 202", code)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("ask: %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("session did not finish after the decline")
	}
}
