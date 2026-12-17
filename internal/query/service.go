// Пакет query собирает прогон вопроса на ядре agentygo: сессия, события,
// журнал. Ядро владеет циклом и вызовами модели, приложение держит тул и запись.
package query

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/trash2bin/agentygo/agent"
	"github.com/trash2bin/agentygo/core"
	"github.com/trash2bin/agentygo/llm"
	kernelprompts "github.com/trash2bin/agentygo/prompts"
	"github.com/trash2bin/agentygo/store"

	"safe-text2sql/internal/audit"
	"safe-text2sql/internal/catalog"
	"safe-text2sql/internal/dialogue"
	"safe-text2sql/internal/exec"
	"safe-text2sql/internal/guard"
	"safe-text2sql/internal/prompts"
	"safe-text2sql/internal/sqlguard"
)

const frontID = "web"

// replyGuard пропускает пустой текст ответа: отказ пользователя приходит без текста,
// а пустой вопрос приложение отклоняет до старта сессии.
type replyGuard struct {
	inner agent.InputGuard
}

func (g replyGuard) Validate(text string) error {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	return g.inner.Validate(text)
}

// ответ вопросу, пока в диалоге идёт другой прогон: так ядро называет
// занятость диалога, а приложение держит ту же формулировку в журнале.
const busyReason = "dialog is busy"

// Dialogues адресует разговор: ядру нужны история и последняя сессия, приложению — профиль диалога.
type Dialogues interface {
	store.ConversationStore
	store.SessionIndex
	Ensure(ctx context.Context, id, owner, profile string) (dialogue.Conversation, error)
}

type Options struct {
	Model    llm.Client
	Store    store.SessionStore
	Plans    store.PlanResolver
	Sessions store.SessionSink
	Usage    store.UsageSink
	Dialogs  Dialogues
	Input    agent.InputGuard
	Guard    *sqlguard.Guard
	Runner   *exec.Runner
	Audit    *audit.Writer
	Catalog  catalog.Catalog
	Settings
	// ModelReady означает, что клиент модели собран, а не что задан ключ: скрипт
	// и заглушка тоже дают готовый клиент.
	ModelReady bool
	Logger     *slog.Logger
}

type Service struct {
	options Options
	prompt  string
	logger  *slog.Logger
	// ядро одно на процесс: сессии запускаются и живут в нём, а тул приходит из вопроса
	agent *agent.Service
}

func New(options Options) (*Service, error) {
	switch {
	case options.ModelReady && options.Model == nil:
		return nil, errors.New("query: model client is required when the model is configured")
	case options.Store == nil || options.Plans == nil || options.Sessions == nil ||
		options.Usage == nil || options.Dialogs == nil:
		return nil, errors.New("query: store is incomplete")
	case options.Input == nil:
		return nil, errors.New("query: input guard is required")
	case options.Guard == nil || options.Runner == nil || options.Audit == nil:
		return nil, errors.New("query: guard, runner and audit are required")
	case options.AgentRole == "":
		return nil, errors.New("query: AgentRole is required")
	case options.MaxRows < 1:
		return nil, errors.New("query: MaxRows must be positive")
	case options.MaxQueryCost <= 0:
		return nil, errors.New("query: MaxQueryCost must be positive")
	case options.ReplyTimeout <= 0:
		return nil, errors.New("query: reply timeout must be positive")
	}
	logger := options.Logger
	if logger == nil {
		logger = slog.Default()
	}
	service := &Service{
		options: options,
		prompt: prompts.System(prompts.SystemData{
			Schema:  options.Catalog.Schema,
			MaxRows: options.MaxRows,
			NoRules: options.NoPromptRules,
		}),
		logger: logger,
	}
	if options.Model == nil {
		return service, nil
	}
	engine, err := agent.NewService(agent.Dependencies{
		LLM:           options.Model,
		Tools:         service.resumedTools,
		Sessions:      options.Store,
		Plans:         options.Plans,
		SessionSink:   options.Sessions,
		UsageSink:     options.Usage,
		Conversations: options.Dialogs,
		Index:         options.Dialogs,
		Guard:         replyGuard{inner: options.Input},
		Logger:        logger,
		Loop: agent.LoopConfig{
			ExtraTurns:         options.ExtraTurns,
			MaxToolParallelism: options.Parallelism,
			WrapUpPrompt:       kernelprompts.WrapUp(),
		},
	})
	if err != nil {
		return nil, err
	}
	if err := engine.RegisterFront(frontID); err != nil {
		return nil, err
	}
	service.agent = engine
	return service, nil
}

// Dialogue отдаёт разговор, в котором пойдёт вопрос: пустой адрес начинает новый,
// а диалог прежнего профиля не продолжается — иначе история стала бы обходом политики.
func (s *Service) Dialogue(ctx context.Context, id string) (string, error) {
	if id == "" {
		return s.newDialogue(ctx)
	}
	conversation, err := s.options.Dialogs.Ensure(ctx, id, id, s.options.AgentRole)
	if err != nil {
		return "", err
	}
	if conversation.Profile == s.options.AgentRole {
		return conversation.ID, nil
	}
	return s.newDialogue(ctx)
}

func (s *Service) newDialogue(ctx context.Context) (string, error) {
	id, err := dialogue.NewID()
	if err != nil {
		return "", err
	}
	if _, err := s.options.Dialogs.Ensure(ctx, id, id, s.options.AgentRole); err != nil {
		return "", err
	}
	return id, nil
}

// Вопрос проходит сессию ядра, ответ берётся из первого успешного вызова тула.
// emit получает кадры по ходу прогона; nil означает «не показывать».
func (s *Service) Ask(ctx context.Context, dialogID, question string, emit func(Event)) (Answer, error) {
	started := time.Now()
	question = strings.TrimSpace(question)
	dialogID, err := s.Dialogue(ctx, dialogID)
	if err != nil {
		return Answer{}, err
	}
	trace := &Trace{}
	sessionID := ""
	send := func(event Event) {
		if event.SessionID == "" {
			event.SessionID = sessionID
		}
		trace.Add(event)
		if emit != nil {
			emit(event)
		}
	}

	if !s.options.ModelReady {
		return s.refuse(ctx, dialogID, question, audit.LayerModel, "model is not configured", trace.Bytes(), started)
	}
	if err := s.options.Input.Validate(question); err != nil {
		return s.refuse(ctx, dialogID, question, audit.LayerGuard, reasonOf(err), trace.Bytes(), started)
	}

	provider, err := s.newProvider()
	if err != nil {
		return Answer{}, err
	}

	session, err := s.agent.Start(ctx, agent.StartRequest{
		FrontID:        frontID,
		UserID:         dialogID,
		ConversationID: dialogID,
		Text:           question,
		SystemPrompt:   s.prompt,
		Tools:          provider,
	})
	if err != nil {
		switch {
		case errors.Is(err, guard.ErrRejected):
			return s.refuse(ctx, dialogID, question, audit.LayerGuard, reasonOf(err), trace.Bytes(), started)
		case errors.Is(err, agent.ErrActiveSession):
			return s.refuse(ctx, dialogID, question, audit.LayerGuard, busyReason, trace.Bytes(), started)
		}
		s.logger.Warn("session did not start", "error", err)
		return s.refuse(ctx, dialogID, question, audit.LayerModel, "model did not answer", trace.Bytes(), started)
	}
	sessionID = session.ID
	send(Event{Kind: "session", Admin: s.options.Admin})
	final := s.drain(ctx, dialogID, session, send)

	outcome, ok := lastOutcome(final.attempts)
	if !ok && final.text != "" && final.result.Status == core.StatusSucceeded {
		return s.answerText(ctx, dialogID, question, final.text, trace.Bytes(), started)
	}
	if !ok {
		reason := final.failure
		if reason == "" {
			reason = stoppedText(final.result)
		}
		if reason == "" {
			reason = "model produced no query"
		}
		return s.refuse(ctx, dialogID, question, audit.LayerModel, reason, trace.Bytes(), started)
	}
	if outcome.Decision != "allowed" {
		return s.refuse(ctx, dialogID, question, outcome.Layer, outcome.Reason, trace.Bytes(), started)
	}

	answer := normalise(Answer{
		SessionID:  session.ID,
		DialogID:   dialogID,
		Decision:   audit.DecisionAllowed,
		Text:       final.text,
		SQL:        outcome.SQL,
		RawSQL:     outcome.RawSQL,
		Columns:    outcome.Columns,
		Rows:       outcome.Rows,
		RowCount:   outcome.RowCount,
		Truncated:  outcome.Truncated,
		DurationMS: int(time.Since(started).Milliseconds()),
	})
	auditID, err := s.write(ctx, audit.Entry{
		Profile:     s.options.AgentRole,
		DialogID:    dialogID,
		Question:    question,
		Fingerprint: Fingerprint(outcome.SQL),
		Decision:    audit.DecisionAllowed,
		DurationMS:  answer.DurationMS,
		RowCount:    answer.RowCount,
		Trace:       trace.Bytes(),
	}, answer)
	if err != nil {
		return Answer{}, err
	}
	answer = normalise(answer)
	answer.AuditID = auditID
	return answer, nil
}
