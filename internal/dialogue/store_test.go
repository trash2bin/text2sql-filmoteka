package dialogue_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/trash2bin/agentygo/core"

	"safe-text2sql/internal/config"
	"safe-text2sql/internal/dialogue"
)

// Стенд поднимается make up && make provision; без DSN случаи пропускаются.
func store(t *testing.T, historyTokens int) *dialogue.Store {
	t.Helper()
	if os.Getenv("REQUIRE_STAND") != "1" && os.Getenv("DATABASE_ADMIN_DSN") == "" {
		t.Skip("DATABASE_ADMIN_DSN is empty")
	}
	settings, err := config.Load()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, settings.AdminDSN)
	if err != nil {
		t.Fatalf("admin pool: %v", err)
	}
	t.Cleanup(pool.Close)
	created, err := dialogue.New(pool, historyTokens)
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	return created
}

func newID(t *testing.T) string {
	t.Helper()
	id, err := dialogue.NewID()
	if err != nil {
		t.Fatalf("id: %v", err)
	}
	return id
}

func state(id, conversationID string, commitSeq int64) core.SessionState {
	return core.SessionState{
		ID:             id,
		UserID:         conversationID,
		ConversationID: conversationID,
		Status:         core.StatusSucceeded,
		Budget:         core.Budget{Model: "scripted", Pool: "paid", MaxTurns: 4},
		Turns:          1,
		CommitSeq:      commitSeq,
	}
}

func message(role core.Role, text string) core.Message {
	return core.Message{Role: role, Parts: []core.Part{{Kind: "text", Text: text}}}
}

func TestCreateAndLoad(t *testing.T) {
	ctx := context.Background()
	dialogs := store(t, 50000)
	id := newID(t)

	created, err := dialogs.Ensure(ctx, id, id, "agent_public")
	if err != nil {
		t.Fatalf("ensure: %v", err)
	}
	if created.Profile != "agent_public" || created.Owner != id {
		t.Fatalf("conversation = %+v, want owner and profile of the creator", created)
	}

	loaded, err := dialogs.LoadConversation(ctx, id)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if loaded.ID != id || loaded.UserID != id {
		t.Fatalf("conversation = %+v, want %s", loaded, id)
	}
	if _, err := dialogs.LoadConversation(ctx, newID(t)); !errors.Is(err, dialogue.ErrNotFound) {
		t.Fatalf("missing conversation err = %v, want ErrNotFound", err)
	}
}

func TestEnsureKeepsProfileAndOwner(t *testing.T) {
	ctx := context.Background()
	dialogs := store(t, 50000)
	id := newID(t)

	if _, err := dialogs.Ensure(ctx, id, id, "agent_public"); err != nil {
		t.Fatalf("ensure: %v", err)
	}
	again, err := dialogs.Ensure(ctx, id, id, "agent_full")
	if err != nil {
		t.Fatalf("ensure again: %v", err)
	}
	if again.Profile != "agent_public" {
		t.Fatalf("profile = %q, want the stored one", again.Profile)
	}
	if _, err := dialogs.Ensure(ctx, id, "someone-else", "agent_public"); !errors.Is(err, dialogue.ErrOwned) {
		t.Fatalf("foreign owner err = %v, want ErrOwned", err)
	}
}

func TestListConversations(t *testing.T) {
	ctx := context.Background()
	dialogs := store(t, 50000)
	owner := newID(t)
	first, second := newID(t), newID(t)

	for _, id := range []string{first, second} {
		if _, err := dialogs.Ensure(ctx, id, owner, "agent_public"); err != nil {
			t.Fatalf("ensure %s: %v", id, err)
		}
	}
	if _, err := dialogs.Ensure(ctx, newID(t), newID(t), "agent_public"); err != nil {
		t.Fatalf("ensure other: %v", err)
	}

	listed, err := dialogs.ListConversations(ctx, owner)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(listed) != 2 {
		t.Fatalf("listed %d conversations, want 2", len(listed))
	}
	if listed[0].ID != second {
		t.Fatalf("first in list = %s, want the latest %s", listed[0].ID, second)
	}
}

func TestCommitTurnAppendsHistory(t *testing.T) {
	ctx := context.Background()
	dialogs := store(t, 50000)
	id := newID(t)
	if _, err := dialogs.Ensure(ctx, id, id, "agent_public"); err != nil {
		t.Fatalf("ensure: %v", err)
	}

	if err := dialogs.CommitTurn(ctx, state(id+"-s1", id, 1), []core.Message{message(core.RoleUser, "покажи фильмы")}); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if err := dialogs.CommitTurn(ctx, state(id+"-s1", id, 2), []core.Message{message(core.RoleAssistant, "вот они")}); err != nil {
		t.Fatalf("commit: %v", err)
	}

	history, err := dialogs.LoadHistory(ctx, id)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if len(history) != 2 || history[0].Role != core.RoleUser || history[1].Role != core.RoleAssistant {
		t.Fatalf("history = %+v, want two messages in order", history)
	}
	loaded, err := dialogs.LoadState(ctx, id+"-s1")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if loaded.CommitSeq != 2 || loaded.ConversationID != id {
		t.Fatalf("state = %+v, want commit 2 of %s", loaded, id)
	}
}

func TestCommitTurnReplayIsNoop(t *testing.T) {
	ctx := context.Background()
	dialogs := store(t, 50000)
	id := newID(t)
	if _, err := dialogs.Ensure(ctx, id, id, "agent_public"); err != nil {
		t.Fatalf("ensure: %v", err)
	}

	turn := state(id+"-s1", id, 1)
	if err := dialogs.CommitTurn(ctx, turn, []core.Message{message(core.RoleUser, "первый")}); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if err := dialogs.CommitTurn(ctx, turn, []core.Message{message(core.RoleUser, "первый")}); err != nil {
		t.Fatalf("replay: %v", err)
	}

	history, err := dialogs.LoadHistory(ctx, id)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if len(history) != 1 {
		t.Fatalf("history = %d messages, want 1 after a replay", len(history))
	}
}

func TestHistoryOrderAcrossSessions(t *testing.T) {
	ctx := context.Background()
	dialogs := store(t, 50000)
	id := newID(t)
	if _, err := dialogs.Ensure(ctx, id, id, "agent_public"); err != nil {
		t.Fatalf("ensure: %v", err)
	}

	if err := dialogs.CommitTurn(ctx, state(id+"-s1", id, 1), []core.Message{message(core.RoleUser, "первый вопрос")}); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if err := dialogs.CommitTurn(ctx, state(id+"-s2", id, 1), []core.Message{message(core.RoleUser, "второй вопрос")}); err != nil {
		t.Fatalf("commit: %v", err)
	}

	history, err := dialogs.LoadHistory(ctx, id)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if len(history) != 2 {
		t.Fatalf("history = %d messages, want 2", len(history))
	}
	if history[0].Parts[0].Text != "первый вопрос" || history[1].Parts[0].Text != "второй вопрос" {
		t.Fatalf("history = %+v, want messages of both sessions in order", history)
	}
}

func TestContextIsTrimmedWhileHistoryIsRaw(t *testing.T) {
	ctx := context.Background()
	dialogs := store(t, 1)
	id := newID(t)
	if _, err := dialogs.Ensure(ctx, id, id, "agent_public"); err != nil {
		t.Fatalf("ensure: %v", err)
	}

	for turn := int64(1); turn <= 3; turn++ {
		if err := dialogs.CommitTurn(ctx, state(id+"-s1", id, turn),
			[]core.Message{message(core.RoleUser, strings.Repeat("я", 64))}); err != nil {
			t.Fatalf("commit: %v", err)
		}
	}

	history, err := dialogs.LoadHistory(ctx, id)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if len(history) != 3 {
		t.Fatalf("history = %d messages, want the whole log", len(history))
	}
	contextMessages, err := dialogs.LoadContext(ctx, id)
	if err != nil {
		t.Fatalf("context: %v", err)
	}
	if len(contextMessages) != 1 {
		t.Fatalf("context = %d messages, want the last one only", len(contextMessages))
	}
}

func TestContextDropsStoredSystemMessages(t *testing.T) {
	ctx := context.Background()
	dialogs := store(t, 50000)
	id := newID(t)
	if _, err := dialogs.Ensure(ctx, id, id, "agent_public"); err != nil {
		t.Fatalf("ensure: %v", err)
	}
	if err := dialogs.CommitTurn(ctx, state(id+"-s1", id, 1), []core.Message{
		message(core.RoleSystem, "старый промпт"),
		message(core.RoleUser, "покажи фильмы"),
	}); err != nil {
		t.Fatalf("commit: %v", err)
	}

	contextMessages, err := dialogs.LoadContext(ctx, id)
	if err != nil {
		t.Fatalf("context: %v", err)
	}
	if len(contextMessages) != 1 || contextMessages[0].Role != core.RoleUser {
		t.Fatalf("context = %+v, want only the user message", contextMessages)
	}
	history, err := dialogs.LoadHistory(ctx, id)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if len(history) != 2 {
		t.Fatalf("history = %d messages, want the raw log", len(history))
	}
}

func TestLatestSession(t *testing.T) {
	ctx := context.Background()
	dialogs := store(t, 50000)
	id := newID(t)
	if _, err := dialogs.Ensure(ctx, id, id, "agent_public"); err != nil {
		t.Fatalf("ensure: %v", err)
	}
	if _, err := dialogs.LatestSession(ctx, id); !errors.Is(err, dialogue.ErrNotFound) {
		t.Fatalf("session of an empty conversation err = %v, want ErrNotFound", err)
	}

	if err := dialogs.CommitTurn(ctx, state(id+"-s1", id, 1), []core.Message{message(core.RoleUser, "первый")}); err != nil {
		t.Fatalf("commit first: %v", err)
	}
	if err := dialogs.CommitTurn(ctx, state(id+"-s2", id, 1), []core.Message{message(core.RoleUser, "второй")}); err != nil {
		t.Fatalf("commit second: %v", err)
	}

	latest, err := dialogs.LatestSession(ctx, id)
	if err != nil {
		t.Fatalf("latest: %v", err)
	}
	if latest.ID != id+"-s2" {
		t.Fatalf("latest session = %s, want the last one", latest.ID)
	}
}

func TestHistorySurvivesRestart(t *testing.T) {
	ctx := context.Background()
	id := newID(t)
	first := store(t, 50000)
	if _, err := first.Ensure(ctx, id, id, "agent_public"); err != nil {
		t.Fatalf("ensure: %v", err)
	}
	if err := first.CommitTurn(ctx, state(id+"-s1", id, 1), []core.Message{message(core.RoleUser, "вопрос")}); err != nil {
		t.Fatalf("commit: %v", err)
	}

	second := store(t, 50000)
	history, err := second.LoadHistory(ctx, id)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if len(history) != 1 || history[0].Parts[0].Text != "вопрос" {
		t.Fatalf("history = %+v, want the recorded message after a new store", history)
	}
	if _, err := second.Ensure(ctx, id, id, "agent_public"); err != nil {
		t.Fatalf("ensure after restart: %v", err)
	}
}
