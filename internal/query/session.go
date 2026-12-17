package query

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/trash2bin/agentygo/core"
	"github.com/trash2bin/agentygo/tools"

	"safe-text2sql/internal/querytool"
)

func (s *Service) newProvider() (*querytool.Provider, error) {
	return querytool.New(querytool.Options{
		Guard:   s.options.Guard,
		Runner:  s.options.Runner,
		MaxCost: s.options.MaxQueryCost,
		Base:    s.options.Catalog.Base,
		Logger:  s.logger,
	})
}

// resumedTools обслуживает сессию без запроса — привязку канала после рестарта:
// прогон исполняет запрос под тем же профилем, а показать исход некому.
func (s *Service) resumedTools(core.SessionRef) tools.ToolProvider {
	provider, err := s.newProvider()
	if err != nil {
		s.logger.Warn("tool provider for a resumed session is not built", "error", err)
		return nil
	}
	return provider
}

// Продолжает сессию, которая ждёт ответа на вопрос модели. Ответ принимается только
// от владельца диалога: чужой адрес разговора дверь отклоняет.
func (s *Service) Reply(ctx context.Context, dialogID, sessionID string, reply core.Reply) error {
	if s.agent == nil {
		return errors.New("query: model is not configured")
	}
	return s.agent.Reply(ctx, sessionID, dialogID, reply)
}

// run итог прогона: терминальный кадр ядра, текст модели и исходы вызовов тула.
type run struct {
	result   core.SessionResult
	text     string
	failure  string
	attempts []querytool.Outcome
}

// Читает события до закрытия канала. Предел работы сессии задаёт бюджет плана, а
// таймер здесь считает только ожидание ответа на встречный вопрос.
func (s *Service) drain(ctx context.Context, dialogID string, session core.Session, emit func(Event)) run {
	pause := time.NewTimer(s.options.ReplyTimeout)
	pause.Stop()
	defer pause.Stop()
	var pauseC <-chan time.Time

	final := run{}
	var text strings.Builder
	for {
		select {
		case event, ok := <-session.Events:
			if !ok {
				final.text = strings.TrimSpace(text.String())
				return final
			}
			if pauseC != nil && event.Kind != core.EventInteraction {
				stopTimer(pause)
				pauseC = nil
			}
			// рассуждение уходит в поток только в админ-режиме; в журнал не пишется
			// никогда: это разбор, а не запись решений
			if event.Kind == core.EventThinking && !s.options.Admin {
				continue
			}
			switch event.Kind {
			case core.EventText:
				text.WriteString(event.Text)
			case core.EventFinalText:
				if event.Text != "" {
					text.Reset()
					text.WriteString(event.Text)
				}
			case core.EventCompleted:
				final.result = resultOf(event, core.StatusSucceeded)
			case core.EventFailed:
				final.result = resultOf(event, core.StatusFailed)
				s.logger.Warn("session failed", "error", event.Error)
			case core.EventCancelled:
				final.result = resultOf(event, core.StatusCancelled)
			case core.EventSuperseded:
				final.result = resultOf(event, core.StatusSuperseded)
			case core.EventExpired:
				final.result = resultOf(event, core.StatusExpired)
			case core.EventInteraction:
				stopTimer(pause)
				pause.Reset(s.options.ReplyTimeout)
				pauseC = pause.C
				emit(eventFrom(event))
				continue
			case core.EventToolFinished:
				if outcome, ok := outcomeOf(event); ok {
					final.attempts = append(final.attempts, outcome)
					frame := eventFrom(event)
					frame.Outcome = outcome.Frame()
					emit(frame)
					continue
				}
			}
			emit(eventFrom(event))
		case <-pauseC:
			s.stop(ctx, dialogID, session.ID, "timeout")
			final.result = core.SessionResult{Status: core.StatusCancelled, Reason: core.StopReasonCancelled}
			final.failure = "timeout"
			final.text = strings.TrimSpace(text.String())
			return final
		case <-ctx.Done():
			s.stop(ctx, dialogID, session.ID, "client disconnected")
			final.result = core.SessionResult{Status: core.StatusCancelled, Reason: core.StopReasonCancelled}
			final.failure = "client disconnected"
			final.text = strings.TrimSpace(text.String())
			return final
		}
	}
}

func resultOf(event core.Event, status core.SessionStatus) core.SessionResult {
	if event.Result != nil {
		return *event.Result
	}
	return core.SessionResult{Status: status}
}

// lastOutcome выбирает исход, на котором модель строила ответ: последний успешный
// запрос, а если успеха не было — последний отказ с его слоем и причиной.
func lastOutcome(attempts []querytool.Outcome) (querytool.Outcome, bool) {
	for index := len(attempts) - 1; index >= 0; index-- {
		if attempts[index].Decision == "allowed" {
			return attempts[index], true
		}
	}
	if len(attempts) > 0 {
		return attempts[len(attempts)-1], true
	}
	return querytool.Outcome{}, false
}

func stopTimer(timer *time.Timer) {
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
}

func (s *Service) stop(ctx context.Context, dialogID, sessionID, reason string) {
	if err := s.agent.Stop(context.WithoutCancel(ctx), sessionID, dialogID); err != nil {
		s.logger.Warn("session stop failed", "session_id", sessionID, "reason", reason, "error", err)
	}
}

// stoppedText переводит остановку сессии в короткую фразу журнала; пусто, если
// прогон дошёл до успеха.
func stoppedText(result core.SessionResult) string {
	switch result.Status {
	case core.StatusSucceeded:
		return ""
	case core.StatusSuperseded:
		return "session superseded"
	case core.StatusExpired:
		return "session expired"
	}
	switch result.Reason {
	case core.StopReasonBudget:
		return "budget exhausted"
	case core.StopReasonCancelled:
		return "session cancelled"
	case core.StopReasonStorageError:
		return "session storage failed"
	case core.StopReasonLLMError:
		return "model did not answer"
	}
	if result.Status == core.StatusCancelled {
		return "session cancelled"
	}
	return "session failed"
}
