package scripted_test

import (
	"context"
	"testing"

	"github.com/trash2bin/agentygo/core"
	"github.com/trash2bin/agentygo/llm"

	"safe-text2sql/internal/scripted"
)

func answer(text string) llm.Response {
	return llm.Response{Message: core.Message{Role: core.RoleAssistant, Parts: []core.Part{{Kind: "text", Text: text}}}}
}

// Два вопроса идут одновременно: каждый обязан идти по своей копии сценария,
// иначе второй сбрасывает первого на начало и тот повторяет первый ответ.
func TestSessionsDoNotResetEachOther(t *testing.T) {
	player := scripted.NewPlayer(scripted.Script{Responses: []llm.Response{
		answer("первый"), answer("второй"), answer("третий"),
	}})
	ctx := context.Background()
	call := func(session string) string {
		t.Helper()
		response, err := player.Stream(ctx, llm.Request{SessionID: session}, func(llm.StreamEvent) error { return nil })
		if err != nil {
			t.Fatalf("сессия %s: %v", session, err)
		}
		return response.Message.Parts[0].Text
	}

	if got := call("a"); got != "первый" {
		t.Fatalf("сессия a: ожидался первый ответ, получен %q", got)
	}
	if got := call("b"); got != "первый" {
		t.Fatalf("сессия b: ожидался первый ответ, получен %q", got)
	}
	if got := call("a"); got != "второй" {
		t.Fatalf("сессия a после вмешательства b: ожидался второй ответ, получен %q", got)
	}
}
