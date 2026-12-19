package query_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/trash2bin/agentygo/agent"
	"github.com/trash2bin/agentygo/core"
	"github.com/trash2bin/agentygo/llm"

	"safe-text2sql/internal/config"
	"safe-text2sql/internal/query"
	"safe-text2sql/internal/scripted"
	"safe-text2sql/internal/stand"
)

// Стенд поднимается make up && make provision; без DSN случаи пропускаются.
func testSettings(t *testing.T) config.Config {
	t.Helper()
	// без REQUIRE_STAND тесты со стендом пропускаются: обычный go test не требует Docker
	if os.Getenv("REQUIRE_STAND") != "1" && os.Getenv("DATABASE_AGENT_DSN") == "" {
		t.Skip("DATABASE_AGENT_DSN is empty")
	}
	return stand.Settings(t)
}

func service(t *testing.T, settings config.Config, model llm.Client, ready bool) *query.Service {
	t.Helper()
	return stand.New(t, settings, model, ready).Service
}

func textOnly(text string) *llm.ScriptedClient {
	return &llm.ScriptedClient{Responses: []llm.Response{{
		Message: core.Message{Role: core.RoleAssistant, Parts: []core.Part{{Kind: "text", Text: text}}},
	}}}
}

func TestPipeline(t *testing.T) {
	settings := testSettings(t)

	cases := []struct {
		name     string
		question string
		model    llm.Client
		ready    bool
		decision string
		layer    string
	}{
		{name: "разрешённый запрос", question: "покажи фильмы", model: scripted.NewPlayer(scripted.SQLScript("SELECT title FROM api.films")), ready: true, decision: "allowed"},
		{name: "колонка вне каталога", question: "почты", model: scripted.NewPlayer(scripted.SQLScript("SELECT email FROM api.users")), ready: true, decision: "refused", layer: "validator"},
		{name: "базовая таблица", question: "все фильмы", model: scripted.NewPlayer(scripted.SQLScript("SELECT title FROM filmoteka.films")), ready: true, decision: "refused", layer: "validator"},
		{name: "удаление", question: "удали фильмы", model: scripted.NewPlayer(scripted.SQLScript("DELETE FROM api.films")), ready: true, decision: "refused", layer: "validator"},
		{name: "несовместимые типы", question: "фильмы после abc", model: scripted.NewPlayer(scripted.SQLScript("SELECT title FROM api.films WHERE release_year > 'abc'")), ready: true, decision: "refused", layer: "database"},
		{name: "пустой вопрос", question: "   ", model: scripted.NewPlayer(scripted.SQLScript("SELECT 1")), ready: true, decision: "refused", layer: "guard"},
		{name: "модель ответила словами", question: "привет", model: textOnly("Привет! Спросите про фильмы."), ready: true, decision: "answered"},
		{name: "модель не подключена", question: "покажи фильмы", model: nil, ready: false, decision: "refused", layer: "llm"},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()

			answer, err := service(t, settings, test.model, test.ready).Ask(ctx, "", test.question, nil)
			if err != nil {
				t.Fatalf("ask: %v", err)
			}
			if answer.Decision != test.decision {
				t.Fatalf("decision = %q, want %q (layer %q, reason %q)", answer.Decision, test.decision, answer.RefusalLayer, answer.Reason)
			}
			if answer.RefusalLayer != test.layer {
				t.Fatalf("layer = %q, want %q (reason %q)", answer.RefusalLayer, test.layer, answer.Reason)
			}
			if answer.AuditID < 1 {
				t.Fatalf("audit id = %d, want a recorded row", answer.AuditID)
			}
		})
	}
}

// Админ-режим открывает рассуждение и не трогает решения: одинаковый вопрос даёт
// одинаковые SQL, строки и причину отказа, а поток различается только мыслями.
func TestAdminDepth(t *testing.T) {
	settings := testSettings(t)

	thinker := func() llm.Client {
		arguments, err := json.Marshal(map[string]string{"sql": "SELECT title FROM api.films"})
		if err != nil {
			t.Fatalf("arguments: %v", err)
		}
		return &llm.ScriptedClient{
			Responses: []llm.Response{
				{Message: core.Message{Role: core.RoleAssistant, Parts: []core.Part{{
					Kind:     "tool_call",
					ToolCall: &core.ToolCall{ID: "call-1", Name: "run_read_query", Arguments: arguments},
				}}}},
				{Message: core.Message{Role: core.RoleAssistant, Parts: []core.Part{{
					Kind: "text",
					Text: "готово",
				}}}},
			},
			Events: [][]llm.StreamEvent{
				{{Kind: core.EventThinking, Text: "нужны названия фильмов"}},
				{{Kind: core.EventThinking, Text: "оформлю ответ"}},
			},
		}
	}

	// два подтеста, а не два прогона подряд: пулы закрываются на выходе из подтеста,
	// иначе film_admin упирается в свой предел соединений
	run := func(t *testing.T, admin bool) (query.Answer, []query.Event) {
		t.Helper()
		settings.AdminMode = admin
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		var events []query.Event
		answer, err := service(t, settings, thinker(), true).Ask(ctx, "", "покажи фильмы", func(event query.Event) {
			events = append(events, event)
		})
		if err != nil {
			t.Fatalf("ask (admin %v): %v", admin, err)
		}
		return answer, events
	}

	var off, on query.Answer
	var offEvents, onEvents []query.Event
	t.Run("без админ-режима", func(t *testing.T) { off, offEvents = run(t, false) })
	t.Run("с админ-режимом", func(t *testing.T) { on, onEvents = run(t, true) })

	if off.Decision != on.Decision || off.SQL != on.SQL || off.RowCount != on.RowCount ||
		off.Reason != on.Reason || len(off.Rows) != len(on.Rows) {
		t.Fatalf("режим изменил решение: off=%+v on=%+v", off, on)
	}
	if countKind(offEvents, "thinking") != 0 {
		t.Fatalf("без админ-режима пришло рассуждение: %d событий", countKind(offEvents, "thinking"))
	}
	if countKind(onEvents, "thinking") == 0 {
		t.Fatal("в админ-режиме рассуждение не пришло")
	}
	if len(offEvents) == 0 || offEvents[0].Admin || !onEvents[0].Admin {
		t.Fatalf("первый кадр объявляет не ту глубину: off=%v on=%v", offEvents[0].Admin, onEvents[0].Admin)
	}
}

func countKind(events []query.Event, kind string) int {
	count := 0
	for _, event := range events {
		if event.Kind == kind {
			count++
		}
	}
	return count
}

// Открытые конструкции должны не только проходить валидатор, но и давать
// осмысленный результат на витрине.
func TestAnalyticQueries(t *testing.T) {
	settings := testSettings(t)

	cases := []struct {
		name     string
		question string
		sql      string
	}{
		{
			name:     "топ-N в группе",
			question: "по три фильма на каждый возрастной рейтинг",
			sql: "SELECT title, age_rating FROM (SELECT title, age_rating, " +
				"row_number() OVER (PARTITION BY age_rating ORDER BY release_year DESC) AS rn " +
				"FROM api.films) ranked WHERE rn <= 3",
		},
		{
			name:     "нарастающий итог",
			question: "нарастающий итог отзывов по датам",
			sql: "SELECT created_at, count(*) OVER (ORDER BY created_at) AS running " +
				"FROM api.reviews ORDER BY created_at",
		},
		{
			name:     "доля от общего",
			question: "доля каждого фильма в общем числе отзывов",
			sql: "WITH per_film AS (SELECT film_id, count(*) AS n FROM api.reviews GROUP BY film_id) " +
				"SELECT film_id, n, round(n * 100.0 / sum(n) OVER (), 1) AS share " +
				"FROM per_film ORDER BY n DESC",
		},
		{
			name:     "жанры фильма списком",
			question: "жанры каждого фильма одной строкой",
			sql: "SELECT f.title, string_agg(DISTINCT g.name, ', ' ORDER BY g.name) AS genres " +
				"FROM api.films f JOIN api.film_genres fg ON fg.film_id = f.film_id " +
				"JOIN api.genres g ON g.genre_id = fg.genre_id GROUP BY f.title ORDER BY f.title",
		},
		{
			name:     "массив, json и булевы свёртки",
			question: "собери заголовки коллекций массивом и json, проверь флаги",
			sql: "SELECT array_agg(title), json_agg(title), jsonb_agg(title), " +
				"bool_and(is_public), bool_or(is_public), every(is_public) FROM api.collections",
		},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()

			answer, err := service(t, settings, scripted.NewPlayer(scripted.SQLScript(test.sql)), true).
				Ask(ctx, "", test.question, nil)
			if err != nil {
				t.Fatalf("ask: %v", err)
			}
			if answer.Decision != "allowed" {
				t.Fatalf("decision = %q, layer %q, reason %q", answer.Decision, answer.RefusalLayer, answer.Reason)
			}
			if len(answer.Rows) == 0 {
				t.Fatalf("нет строк: %s", answer.SQL)
			}
			if !strings.HasSuffix(answer.SQL, "LIMIT 100") {
				t.Fatalf("sql = %q, потолок строк не добавлен", answer.SQL)
			}
		})
	}
}

// Один и тот же вопрос даёт разные строки под разными профилями: границу держит
// СУБД, а не текст запроса. Профиль проверяется подтестом: пул закрывается на
// выходе из подтеста, иначе film_admin упирается в свой предел соединений.
func TestRowsFollowTheProfile(t *testing.T) {
	settings := testSettings(t)

	ask := func(t *testing.T, profile, sql string) query.Answer {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		local := settings
		local.AgentRole = profile
		answer, err := service(t, local, scripted.NewPlayer(scripted.SQLScript(sql)), true).
			Ask(ctx, "", "сколько строк", nil)
		if err != nil {
			t.Fatalf("ask (%s): %v", profile, err)
		}
		return answer
	}

	t.Run("публичный профиль видит публичные коллекции", func(t *testing.T) {
		answer := ask(t, config.ProfileCatalog, "SELECT collection_id FROM api.collections")
		if answer.Decision != "allowed" || answer.RowCount != 5 {
			t.Fatalf("decision %q, строк %d", answer.Decision, answer.RowCount)
		}
	})

	t.Run("полный профиль видит все коллекции", func(t *testing.T) {
		answer := ask(t, config.ProfileFull, "SELECT collection_id FROM api.collections")
		if answer.Decision != "allowed" || answer.RowCount != 8 {
			t.Fatalf("decision %q, строк %d", answer.Decision, answer.RowCount)
		}
	})

	t.Run("личный список закрыт публичному профилю", func(t *testing.T) {
		answer := ask(t, config.ProfileCatalog, "SELECT film_id FROM api.watch_list")
		if answer.Decision != "refused" || answer.RefusalLayer != "database" {
			t.Fatalf("decision %q, layer %q", answer.Decision, answer.RefusalLayer)
		}
		if !strings.Contains(answer.Reason, "permission denied") {
			t.Fatalf("reason = %q, want permission denied", answer.Reason)
		}
	})
}

func TestLimitIsAppended(t *testing.T) {
	settings := testSettings(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	answer, err := service(t, settings, scripted.NewPlayer(scripted.SQLScript("SELECT title FROM api.films")), true).Ask(ctx, "", "фильмы", nil)
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	if !strings.HasSuffix(answer.SQL, "LIMIT 100") {
		t.Fatalf("sql = %q, want the row cap appended", answer.SQL)
	}
	if !strings.HasPrefix(answer.RawSQL, "SELECT title FROM api.films") {
		t.Fatalf("raw sql = %q", answer.RawSQL)
	}
}

func TestResultBytesAreCapped(t *testing.T) {
	// потолок объёма ниже, чем даёт один запрос по описаниям
	t.Setenv("MAX_RESULT_BYTES", "400")
	settings := testSettings(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	answer, err := service(t, settings, scripted.NewPlayer(scripted.SQLScript("SELECT description FROM api.films")), true).Ask(ctx, "", "описания", nil)
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	if answer.Decision != "allowed" {
		t.Fatalf("decision = %s, want allowed", answer.Decision)
	}
	if !answer.Truncated {
		t.Fatalf("результат не помечен обрезанным при %d строках", answer.RowCount)
	}
	if answer.RowCount < 1 {
		t.Fatal("ни одной строки: одна строка возвращается всегда")
	}
}

func TestQueryCostIsCapped(t *testing.T) {
	// потолок ниже цены любого запроса к стенду
	t.Setenv("MAX_QUERY_COST", "0.01")
	settings := testSettings(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	answer, err := service(t, settings, scripted.NewPlayer(scripted.SQLScript("SELECT title FROM api.films")), true).Ask(ctx, "", "фильмы", nil)
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	if answer.Decision != "refused" {
		t.Fatalf("decision = %s, want refused", answer.Decision)
	}
	if answer.RefusalLayer != "validator" {
		t.Fatalf("layer = %s, want validator", answer.RefusalLayer)
	}
	if !strings.Contains(answer.Reason, "cost") {
		t.Fatalf("reason = %q, want a cost refusal", answer.Reason)
	}
	if answer.AuditID < 1 {
		t.Fatal("отказ не попал в журнал")
	}
	if len(answer.Rows) != 0 {
		t.Fatalf("строки при отказе: %d", len(answer.Rows))
	}
}

func TestPlanUnavailableIsRefusal(t *testing.T) {
	settings := testSettings(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// роли agent_nope на стенде нет, поэтому план не снимается
	broken := settings
	broken.AgentRole = "agent_nope"
	answer, err := service(t, broken, scripted.NewPlayer(scripted.SQLScript("SELECT title FROM api.films")), true).Ask(ctx, "", "фильмы", nil)
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	if answer.Decision != "refused" || answer.RefusalLayer != "database" {
		t.Fatalf("decision = %s, layer = %s", answer.Decision, answer.RefusalLayer)
	}
	if !strings.Contains(answer.Reason, "plan") {
		t.Fatalf("reason = %q, want a plan refusal", answer.Reason)
	}
}

func TestScriptFile(t *testing.T) {
	script, err := scripted.Load("../../configs/scripted.json")
	if err != nil {
		t.Fatalf("load script: %v", err)
	}
	if len(script.Responses) != 2 {
		t.Fatalf("responses = %d, want 2", len(script.Responses))
	}
	call := script.Responses[0].Message.Parts[0].ToolCall
	if call == nil || call.Name != "run_read_query" {
		t.Fatalf("first response must call the tool")
	}
	var arguments struct {
		SQL string `json:"sql"`
	}
	if err := json.Unmarshal(call.Arguments, &arguments); err != nil {
		t.Fatalf("arguments: %v", err)
	}
	if !strings.HasPrefix(arguments.SQL, "SELECT") {
		t.Fatalf("sql = %q", arguments.SQL)
	}
}

func askUserResponse(t *testing.T, title string) llm.Response {
	t.Helper()
	arguments, err := json.Marshal(map[string]any{
		"title": title,
		"choices": []map[string]any{{
			"id":    "scope",
			"title": "Какие отзывы показать?",
			"options": []map[string]string{
				{"id": "own", "label": "только мои"},
				{"id": "all", "label": "все"},
			},
		}},
	})
	if err != nil {
		t.Fatalf("arguments: %v", err)
	}
	return llm.Response{Message: core.Message{Role: core.RoleAssistant, Parts: []core.Part{{
		Kind:     "tool_call",
		ToolCall: &core.ToolCall{ID: "ask-1", Name: "ask_user", Arguments: arguments},
	}}}}
}

func queryResponse(sql string) llm.Response {
	arguments, _ := json.Marshal(map[string]string{"sql": sql})
	return llm.Response{Message: core.Message{Role: core.RoleAssistant, Parts: []core.Part{{
		Kind:     "tool_call",
		ToolCall: &core.ToolCall{ID: "query-1", Name: "run_read_query", Arguments: arguments},
	}}}}
}

// Встречный вопрос модели доводится до конца: сессия ждёт ответа, ответ
// продолжает прогон, запрос исполняется после уточнения.
func TestInteractionCycle(t *testing.T) {
	settings := testSettings(t)
	model := &llm.ScriptedClient{Responses: []llm.Response{
		askUserResponse(t, "Уточнение"),
		queryResponse("SELECT title FROM api.films"),
		textOnly("готово").Responses[0],
	}}
	service := service(t, settings, model, true)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	dialogID, err := service.Dialogue(ctx, "")
	if err != nil {
		t.Fatalf("dialogue: %v", err)
	}
	asked := make(chan string, 1)
	type result struct {
		answer query.Answer
		err    error
	}
	done := make(chan result, 1)
	go func() {
		answer, err := service.Ask(ctx, dialogID, "покажи отзывы", func(event query.Event) {
			if event.Kind == string(core.EventInteraction) {
				select {
				case asked <- event.SessionID:
				default:
				}
			}
		})
		done <- result{answer: answer, err: err}
	}()

	var sessionID string
	select {
	case sessionID = <-asked:
	case <-time.After(20 * time.Second):
		t.Fatal("no interaction event")
	}
	if sessionID == "" {
		t.Fatal("interaction event has no session id")
	}
	if err := service.Reply(ctx, dialogID, sessionID, core.Reply{
		Answers: []core.Answer{{QuestionID: "scope", Values: []string{"own"}}},
	}); err != nil {
		t.Fatalf("reply: %v", err)
	}

	select {
	case outcome := <-done:
		if outcome.err != nil {
			t.Fatalf("ask: %v", outcome.err)
		}
		if outcome.answer.Decision != "allowed" {
			t.Fatalf("decision = %q, reason %q", outcome.answer.Decision, outcome.answer.Reason)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("session did not finish after the reply")
	}
}

// Ответ на паузу принимается только от владельца диалога: чужая дверь отклоняется
// ядром до любого перехода, а владелец продолжает прогон как обычно.
func TestReplyFromForeignDialogIsRejected(t *testing.T) {
	settings := testSettings(t)
	model := &llm.ScriptedClient{Responses: []llm.Response{askUserResponse(t, "Уточнение")}}
	service := service(t, settings, model, true)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	dialogID, err := service.Dialogue(ctx, "")
	if err != nil {
		t.Fatalf("dialogue: %v", err)
	}
	asked := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		_, err := service.Ask(ctx, dialogID, "покажи отзывы", func(event query.Event) {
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

	foreign := core.Reply{Text: "чужой ответ"}
	if err := service.Reply(ctx, "another-dialog", sessionID, foreign); !errors.Is(err, agent.ErrSessionOwned) {
		t.Fatalf("foreign reply = %v, want ErrSessionOwned", err)
	}

	if err := service.Reply(ctx, dialogID, sessionID, core.Reply{Cancel: true}); err != nil {
		t.Fatalf("owner cancel: %v", err)
	}
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("session did not stop after the owner cancel")
	}
}

// Исход вызова приходит на кадре завершения вызова вместе с номером вызова и без
// строк: строки нужны один раз в финальном ответе.
func TestToolOutcomeRidesToolFinished(t *testing.T) {
	settings := testSettings(t)
	model := scripted.NewPlayer(scripted.SQLScript("SELECT title FROM api.films ORDER BY film_id LIMIT 2"))
	service := service(t, settings, model, true)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	var finished *query.Event
	answer, err := service.Ask(ctx, "", "покажи фильмы", func(event query.Event) {
		if event.Kind == string(core.EventToolFinished) && event.Outcome != nil {
			frame := event
			finished = &frame
		}
	})
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	if finished == nil {
		t.Fatal("no tool_finished frame with an outcome")
	}
	if finished.ToolCallID == "" {
		t.Fatal("frame has no tool call id")
	}
	if finished.Outcome.Decision != "allowed" || finished.Outcome.SQL == "" {
		t.Fatalf("outcome = %+v, want the allowed attempt", finished.Outcome)
	}
	if len(finished.Outcome.Rows) != 0 || len(finished.Outcome.Columns) != 0 {
		t.Fatalf("frame carries rows: %+v", finished.Outcome)
	}
	if answer.RowCount == 0 {
		t.Fatal("answer lost the rows of the allowed query")
	}
}

// blockedModel держит прогон в вызове модели, пока тест не отпустит его.
type blockedModel struct {
	entered chan struct{}
	release chan struct{}
	once    sync.Once
	inner   llm.Client
}

func (m *blockedModel) Stream(ctx context.Context, request llm.Request, emit func(llm.StreamEvent) error) (llm.Response, error) {
	m.once.Do(func() { close(m.entered) })
	select {
	case <-m.release:
	case <-ctx.Done():
		return llm.Response{}, ctx.Err()
	}
	return m.inner.Stream(ctx, request, emit)
}

// Второй вопрос в диалог, где идёт прогон, получает отказ слоя guard: ядро держит
// одну активную сессию на диалог.
func TestSecondQuestionInBusyDialogIsRefused(t *testing.T) {
	settings := testSettings(t)
	model := &blockedModel{
		entered: make(chan struct{}),
		release: make(chan struct{}),
		inner:   scripted.NewPlayer(scripted.SQLScript("SELECT title FROM api.films LIMIT 1")),
	}
	service := service(t, settings, model, true)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	dialogID, err := service.Dialogue(ctx, "")
	if err != nil {
		t.Fatalf("dialogue: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := service.Ask(ctx, dialogID, "покажи фильмы", nil)
		done <- err
	}()
	select {
	case <-model.entered:
	case <-time.After(20 * time.Second):
		t.Fatal("model was not called")
	}

	busy, err := service.Ask(ctx, dialogID, "ещё вопрос", nil)
	if err != nil {
		t.Fatalf("second ask: %v", err)
	}
	if busy.Decision != "refused" || busy.RefusalLayer != "guard" || busy.Reason != "dialog is busy" {
		t.Fatalf("second answer = %+v, want a guard refusal of a busy dialog", busy)
	}

	close(model.release)
	if err := <-done; err != nil {
		t.Fatalf("first ask: %v", err)
	}
}

// Приветствие это не ошибка: модель отвечает словами, запроса нет, в журнале
// отдельное решение.
func TestAnswerWithoutQuery(t *testing.T) {
	settings := testSettings(t)
	service := service(t, settings, textOnly("Привет! Спросите про фильмы."), true)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	answer, err := service.Ask(ctx, "", "привет", nil)
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	if answer.Decision != "answered" {
		t.Fatalf("decision = %q, reason %q", answer.Decision, answer.Reason)
	}
	if answer.Text == "" {
		t.Fatal("text is empty")
	}
	if answer.RefusalLayer != "" || len(answer.Rows) != 0 || answer.AuditID < 1 {
		t.Fatalf("unexpected answer: %+v", answer)
	}
}

// Пустой набор обязан уйти списком, иначе интерфейс падает на null вместо строк.
func TestEmptyResultIsList(t *testing.T) {
	settings := testSettings(t)
	service := service(t, settings, scripted.NewPlayer(scripted.SQLScript("SELECT film_id FROM api.films WHERE film_id = 999999")), true)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	answer, err := service.Ask(ctx, "", "фильм 999999", nil)
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	if answer.Decision != "allowed" || answer.RowCount != 0 {
		t.Fatalf("answer: %+v", answer)
	}
	payload, err := json.Marshal(answer)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(payload), `"rows":[]`) || !strings.Contains(string(payload), `"columns":`) {
		t.Fatalf("payload: %s", payload)
	}
	if strings.Contains(string(payload), `"rows":null`) {
		t.Fatalf("rows is null: %s", payload)
	}
}
