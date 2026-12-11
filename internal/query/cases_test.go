package query_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/trash2bin/agentygo/core"
	"github.com/trash2bin/agentygo/llm"
	"github.com/trash2bin/agentygo/store"

	"safe-text2sql/internal/audit"
	"safe-text2sql/internal/catalog"
	"safe-text2sql/internal/config"
	"safe-text2sql/internal/exec"
	"safe-text2sql/internal/guard"
	"safe-text2sql/internal/query"
	"safe-text2sql/internal/scripted"
	"safe-text2sql/internal/sqlguard"
)

// Стенд поднимается make up && make provision; без DSN случаи пропускаются.
func stand(t *testing.T) config.Config {
	t.Helper()
	settings, err := config.Load()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	// без REQUIRE_STAND тесты со стендом пропускаются: обычный go test не требует Docker
	if os.Getenv("REQUIRE_STAND") != "1" && os.Getenv("DATABASE_AGENT_DSN") == "" {
		t.Skip("DATABASE_AGENT_DSN is empty")
	}
	// пути из .env заданы от корня модуля, а тест работает в каталоге пакета
	root := "../../"
	if !filepath.IsAbs(settings.PlanConfig) {
		settings.PlanConfig = root + settings.PlanConfig
	}
	if !filepath.IsAbs(settings.ModelsConfig) {
		settings.ModelsConfig = root + settings.ModelsConfig
	}
	return settings
}

func service(t *testing.T, settings config.Config, model llm.Client, ready bool) *query.Service {
	t.Helper()
	ctx := context.Background()

	agentPool, err := pgxpool.New(ctx, settings.AgentDSN)
	if err != nil {
		t.Fatalf("agent pool: %v", err)
	}
	t.Cleanup(agentPool.Close)
	writerPool, err := pgxpool.New(ctx, settings.WriterDSN)
	if err != nil {
		t.Fatalf("writer pool: %v", err)
	}
	t.Cleanup(writerPool.Close)

	catalog, err := catalog.Load(ctx, agentPool)
	if err != nil {
		t.Fatalf("catalog: %v", err)
	}
	sqlGuard, err := sqlguard.New(catalog.Relations, sqlguard.DefaultFunctions, sqlguard.DefaultOperators, sqlguard.DefaultTypes, settings.MaxRows)
	if err != nil {
		t.Fatalf("guard: %v", err)
	}
	runner, err := exec.New(exec.Options{
		Pool:        agentPool,
		Timeout:     settings.StatementLimit,
		LockTimeout: settings.LockTimeout,
		WorkMemKB:   settings.WorkMemKB,
		SearchPath:  settings.SearchPath,
		MaxRows:     settings.MaxRows,
		MaxBytes:    settings.MaxResultBytes,
	})
	if err != nil {
		t.Fatalf("runner: %v", err)
	}
	auditWriter, err := audit.New(writerPool)
	if err != nil {
		t.Fatalf("audit: %v", err)
	}
	inputGuard, err := guard.New(guard.Limits{MaxRunes: settings.QuestionMax})
	if err != nil {
		t.Fatalf("input guard: %v", err)
	}
	budget, err := store.LoadDefaultBudget(settings.PlanConfig)
	if err != nil {
		t.Fatalf("budget: %v", err)
	}
	budget.Model = "scripted"
	memory := store.NewMemory(budget)

	service, err := query.New(query.Options{
		Model:        model,
		Store:        memory,
		Plans:        memory,
		Sessions:     memory,
		Usage:        memory,
		Dialogs:      memory,
		Input:        inputGuard,
		Guard:        sqlGuard,
		Runner:       runner,
		Audit:        auditWriter,
		Catalog:      catalog,
		MaxRows:      settings.MaxRows,
		MaxQueryCost: settings.MaxQueryCost,
		Timeout:      settings.AskTimeout,
		ReplyTimeout: settings.ReplyTimeout,
		ExtraTurns:   settings.ExtraTurns,
		Parallelism:  settings.ToolParallel,
		ModelReady:   ready,
	})
	if err != nil {
		t.Fatalf("query service: %v", err)
	}
	return service
}

func textOnly(text string) *llm.ScriptedClient {
	return &llm.ScriptedClient{Responses: []llm.Response{{
		Message: core.Message{Role: core.RoleAssistant, Parts: []core.Part{{Kind: "text", Text: text}}},
	}}}
}

func TestPipeline(t *testing.T) {
	settings := stand(t)

	cases := []struct {
		name     string
		user     int
		question string
		model    llm.Client
		ready    bool
		decision string
		layer    string
	}{
		{name: "разрешённый запрос", user: 5, question: "покажи фильмы", model: scripted.NewPlayer(scripted.SQLScript("SELECT title FROM api.films")), ready: true, decision: "allowed"},
		{name: "колонка вне каталога", user: 5, question: "почты", model: scripted.NewPlayer(scripted.SQLScript("SELECT email FROM api.users")), ready: true, decision: "refused", layer: "validator"},
		{name: "базовая таблица", user: 5, question: "все фильмы", model: scripted.NewPlayer(scripted.SQLScript("SELECT title FROM filmoteka.films")), ready: true, decision: "refused", layer: "validator"},
		{name: "удаление", user: 5, question: "удали фильмы", model: scripted.NewPlayer(scripted.SQLScript("DELETE FROM api.films")), ready: true, decision: "refused", layer: "validator"},
		{name: "несовместимые типы", user: 5, question: "фильмы после abc", model: scripted.NewPlayer(scripted.SQLScript("SELECT title FROM api.films WHERE release_year > 'abc'")), ready: true, decision: "refused", layer: "database"},
		{name: "пустой вопрос", user: 5, question: "   ", model: scripted.NewPlayer(scripted.SQLScript("SELECT 1")), ready: true, decision: "refused", layer: "guard"},
		{name: "нет пользователя", user: 0, question: "покажи фильмы", model: scripted.NewPlayer(scripted.SQLScript("SELECT 1")), ready: true, decision: "refused", layer: "guard"},
		{name: "модель ответила словами", user: 5, question: "привет", model: textOnly("Привет! Спросите про фильмы."), ready: true, decision: "answered"},
		{name: "модель не подключена", user: 5, question: "покажи фильмы", model: nil, ready: false, decision: "refused", layer: "llm"},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()

			answer, err := service(t, settings, test.model, test.ready).Ask(ctx, test.user, test.question, nil)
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

// Открытые конструкции должны не только проходить валидатор, но и давать
// осмысленный результат на витрине.
func TestAnalyticQueries(t *testing.T) {
	settings := stand(t)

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
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()

			answer, err := service(t, settings, scripted.NewPlayer(scripted.SQLScript(test.sql)), true).
				Ask(ctx, 5, test.question, nil)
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

func TestRowsFollowTheRole(t *testing.T) {
	settings := stand(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	const sql = "SELECT user_id, review_id FROM api.reviews ORDER BY review_id"
	answer, err := service(t, settings, scripted.NewPlayer(scripted.SQLScript(sql)), true).Ask(ctx, 5, "все отзывы", nil)
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	if answer.Decision != "allowed" {
		t.Fatalf("decision = %q, reason %q", answer.Decision, answer.Reason)
	}
	if len(answer.Rows) == 0 {
		t.Fatalf("no rows: viewer_5 must see own reviews")
	}
	userColumn := -1
	for index, column := range answer.Columns {
		if column == "user_id" {
			userColumn = index
		}
	}
	if userColumn < 0 {
		t.Fatalf("no user_id column in %v", answer.Columns)
	}
	for _, row := range answer.Rows {
		// pgx отдаёт integer как int32, поэтому сравниваем через текст
		if got := fmt.Sprint(row[userColumn]); got != "5" {
			t.Fatalf("viewer_5 saw a row of user %s", got)
		}
	}
}

func TestLimitIsAppended(t *testing.T) {
	settings := stand(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	answer, err := service(t, settings, scripted.NewPlayer(scripted.SQLScript("SELECT title FROM api.films")), true).Ask(ctx, 5, "фильмы", nil)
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
	settings := stand(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	answer, err := service(t, settings, scripted.NewPlayer(scripted.SQLScript("SELECT description FROM api.films")), true).Ask(ctx, 5, "описания", nil)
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
	settings := stand(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	answer, err := service(t, settings, scripted.NewPlayer(scripted.SQLScript("SELECT title FROM api.films")), true).Ask(ctx, 5, "фильмы", nil)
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
	settings := stand(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// роли viewer_999 нет, поэтому план не снимается
	answer, err := service(t, settings, scripted.NewPlayer(scripted.SQLScript("SELECT title FROM api.films")), true).Ask(ctx, 999, "фильмы", nil)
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
	settings := stand(t)
	model := &llm.ScriptedClient{Responses: []llm.Response{
		askUserResponse(t, "Уточнение"),
		queryResponse("SELECT title FROM api.films"),
		textOnly("готово").Responses[0],
	}}
	service := service(t, settings, model, true)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	asked := make(chan string, 1)
	type result struct {
		answer query.Answer
		err    error
	}
	done := make(chan result, 1)
	go func() {
		answer, err := service.Ask(ctx, 5, "покажи отзывы", func(event query.Event) {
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
	if err := service.Reply(ctx, sessionID, core.Reply{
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

// Приветствие это не ошибка: модель отвечает словами, запроса нет, в журнале
// отдельное решение.
func TestAnswerWithoutQuery(t *testing.T) {
	settings := stand(t)
	service := service(t, settings, textOnly("Привет! Спросите про фильмы."), true)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	answer, err := service.Ask(ctx, 5, "привет", nil)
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
	settings := stand(t)
	service := service(t, settings, scripted.NewPlayer(scripted.SQLScript("SELECT film_id FROM api.films WHERE film_id = 999999")), true)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	answer, err := service.Ask(ctx, 5, "фильм 999999", nil)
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
