package query_test

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/trash2bin/agentygo/core"
	"github.com/trash2bin/agentygo/llm"

	"safe-text2sql/internal/audit"
	"safe-text2sql/internal/scripted"
	"safe-text2sql/internal/stand"
)

// recorder запоминает запросы к модели: по ним видно, что ушло в контекст.
type recorder struct {
	mu    sync.Mutex
	inner llm.Client
	seen  []llm.Request
}

func newRecorder(sql string) *recorder {
	return &recorder{inner: scripted.NewPlayer(scripted.SQLScript(sql))}
}

func (r *recorder) Stream(ctx context.Context, request llm.Request, emit func(llm.StreamEvent) error) (llm.Response, error) {
	r.mu.Lock()
	r.seen = append(r.seen, request)
	r.mu.Unlock()
	return r.inner.Stream(ctx, request, emit)
}

func (r *recorder) requests() []llm.Request {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]llm.Request{}, r.seen...)
}

func (r *recorder) first() llm.Request {
	requests := r.requests()
	if len(requests) == 0 {
		return llm.Request{}
	}
	return requests[0]
}

func textOf(messages []core.Message) string {
	var builder strings.Builder
	for _, message := range messages {
		for _, part := range message.Parts {
			builder.WriteString(part.Text)
			builder.WriteString(" ")
		}
	}
	return builder.String()
}

func toolResults(messages []core.Message) int {
	count := 0
	for _, message := range messages {
		for _, part := range message.Parts {
			if part.ToolResult != nil {
				count++
			}
		}
	}
	return count
}

func TestSecondQuestionSeesTheFirst(t *testing.T) {
	settings := testSettings(t)
	model := newRecorder("SELECT title FROM api.films ORDER BY film_id LIMIT 3")
	service := service(t, settings, model, true)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	first, err := service.Ask(ctx, "", "покажи фильмы", nil)
	if err != nil {
		t.Fatalf("first ask: %v", err)
	}
	if first.Decision != audit.DecisionAllowed || first.DialogID == "" {
		t.Fatalf("first answer = %+v, want an allowed run with a dialogue", first)
	}

	second, err := service.Ask(ctx, first.DialogID, "а теперь три верхних", nil)
	if err != nil {
		t.Fatalf("second ask: %v", err)
	}
	if second.Decision != audit.DecisionAllowed {
		t.Fatalf("second answer = %+v, want allowed", second)
	}
	if second.DialogID != first.DialogID {
		t.Fatalf("dialog = %s, want the same %s", second.DialogID, first.DialogID)
	}

	requests := model.requests()
	if len(requests) < 3 {
		t.Fatalf("model calls = %d, want the second question to reach the model", len(requests))
	}
	context := requests[len(requests)-1]
	if context.ConversationID != first.DialogID {
		t.Fatalf("conversation = %q, want %q", context.ConversationID, first.DialogID)
	}
	if !strings.Contains(textOf(context.Messages), "покажи фильмы") {
		t.Fatalf("context has no first question: %s", textOf(context.Messages))
	}
	if toolResults(context.Messages) == 0 {
		t.Fatal("context has no result of the first tool call")
	}
}

func TestProfileChangeStartsNewDialog(t *testing.T) {
	settings := testSettings(t)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	catalog := service(t, settings, newRecorder("SELECT title FROM api.films LIMIT 1"), true)
	first, err := catalog.Ask(ctx, "", "покажи фильмы", nil)
	if err != nil {
		t.Fatalf("first ask: %v", err)
	}

	full := settings
	full.AgentRole = "agent_full"
	model := newRecorder("SELECT title FROM api.films LIMIT 1")
	answer, err := service(t, full, model, true).Ask(ctx, first.DialogID, "а теперь ещё раз", nil)
	if err != nil {
		t.Fatalf("ask under another profile: %v", err)
	}
	if answer.DialogID == first.DialogID {
		t.Fatalf("dialog = %s, want a new one after the profile change", answer.DialogID)
	}
	if strings.Contains(textOf(model.first().Messages), "покажи фильмы") {
		t.Fatal("history of the previous profile reached the model")
	}
}

func TestHistoryIsNotExecuted(t *testing.T) {
	settings := testSettings(t)
	if os.Getenv("REQUIRE_STAND") != "1" && os.Getenv("DATABASE_ADMIN_DSN") == "" {
		t.Skip("DATABASE_ADMIN_DSN is empty")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, settings.AdminDSN)
	if err != nil {
		t.Fatalf("admin pool: %v", err)
	}
	t.Cleanup(pool.Close)
	journal, err := audit.New(pool)
	if err != nil {
		t.Fatalf("audit: %v", err)
	}

	service := service(t, settings, newRecorder("SELECT title FROM api.films LIMIT 1"), true)
	first, err := service.Ask(ctx, "", "покажи фильмы", nil)
	if err != nil {
		t.Fatalf("first ask: %v", err)
	}
	if _, err := service.Ask(ctx, first.DialogID, "а теперь ещё раз", nil); err != nil {
		t.Fatalf("second ask: %v", err)
	}

	records, err := journal.Recent(ctx, 50, "", first.DialogID)
	if err != nil {
		t.Fatalf("journal: %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("records = %d, want one per question", len(records))
	}
	for _, record := range records {
		if record.DialogID != first.DialogID || record.Decision != audit.DecisionAllowed {
			t.Fatalf("record = %+v, want the dialogue of the question", record)
		}
	}
}

// Пауза, оставшаяся в хранилище от прежнего процесса, закрывается новым вопросом:
// иначе она висела бы в ожидании навсегда.
func TestNewQuestionClosesStoredPause(t *testing.T) {
	settings := testSettings(t)
	if os.Getenv("REQUIRE_STAND") != "1" && os.Getenv("DATABASE_ADMIN_DSN") == "" {
		t.Skip("DATABASE_ADMIN_DSN is empty")
	}
	env := stand.New(t, settings, newRecorder("SELECT title FROM api.films ORDER BY film_id LIMIT 3"), true)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	dialogID, err := env.Service.Dialogue(ctx, "")
	if err != nil {
		t.Fatalf("dialogue: %v", err)
	}
	interaction := &core.Interaction{
		ID:       "ask-1",
		Title:    "Уточнение",
		FreeText: []core.FreeTextQuestion{{ID: "scope", Title: "Что показать?", Required: true}},
	}
	paused := core.SessionState{
		ID:             dialogID + "-paused",
		UserID:         dialogID,
		ConversationID: dialogID,
		Status:         core.StatusWaiting,
		Budget:         core.Budget{Model: "scripted", Pool: "paid", MaxTurns: 4},
		Turns:          1,
		PendingInput:   interaction,
		PendingCallID:  interaction.ID,
		CommitSeq:      1,
	}
	if err := env.Dialogs.CommitTurn(ctx, paused, []core.Message{{
		Role:  core.RoleUser,
		Parts: []core.Part{{Kind: "text", Text: "покажи фильмы"}},
	}}); err != nil {
		t.Fatalf("commit pause: %v", err)
	}

	answer, err := env.Service.Ask(ctx, dialogID, "покажи фильмы", nil)
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	if answer.Decision != audit.DecisionAllowed {
		t.Fatalf("answer = %+v, want allowed", answer)
	}
	stored, err := env.Dialogs.LoadState(ctx, paused.ID)
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if stored.Status != core.StatusSuperseded {
		t.Fatalf("status = %q, want the stored pause superseded", stored.Status)
	}
}
