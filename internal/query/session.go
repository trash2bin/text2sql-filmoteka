package query

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/trash2bin/agentygo/agent"
	"github.com/trash2bin/agentygo/core"
	kernelprompts "github.com/trash2bin/agentygo/prompts"
	"github.com/trash2bin/agentygo/tools"

	"safe-text2sql/internal/querytool"
)

func (s *Service) assemble(provider *querytool.Provider) (*agent.Service, error) {
	return agent.NewService(agent.Dependencies{
		LLM: s.options.Model,
		// провайдер создан на вопрос и несёт роль пользователя внутри себя, поэтому
		// адрес сессии ему не нужен: экземпляр и есть скоуп (Д16)
		Tools:         func(core.SessionRef) tools.ToolProvider { return provider },
		Sessions:      s.options.Store,
		Plans:         s.options.Plans,
		SessionSink:   s.options.Sessions,
		UsageSink:     s.options.Usage,
		Conversations: s.options.Dialogs,
		Guard:         s.options.Input,
		Logger:        s.logger,
		Loop: agent.LoopConfig{
			ExtraTurns:         s.options.ExtraTurns,
			MaxToolParallelism: s.options.Parallelism,
			WrapUpPrompt:       kernelprompts.WrapUp(),
		},
	})
}

// Продолжает сессию, которая ждёт ответа на вопрос модели.
func (s *Service) Reply(ctx context.Context, sessionID string, reply core.Reply) error {
	s.mu.Lock()
	service, ok := s.active[sessionID]
	s.mu.Unlock()
	if !ok {
		return errors.New("query: session is not waiting for a reply")
	}
	return service.Reply(ctx, sessionID, reply)
}

func (s *Service) hold(sessionID string, service *agent.Service) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.active[sessionID] = service
}

func (s *Service) release(sessionID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.active, sessionID)
}

// Читает события до закрытия канала или до истечения времени. Ожидание ответа
// пользователя продлевает предел: оно не считается работой модели.
func (s *Service) drain(ctx context.Context, service *agent.Service, session agent.Session, observations <-chan querytool.Outcome, emit func(Event)) (core.SessionStatus, string, string) {
	timer := time.NewTimer(s.options.Timeout)
	defer timer.Stop()

	var status core.SessionStatus
	var failure string
	var text strings.Builder
	for {
		select {
		case event, ok := <-session.Events:
			if !ok {
				return status, failure, strings.TrimSpace(text.String())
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
				status = core.StatusSucceeded
			case core.EventFailed:
				status = core.StatusFailed
				failure = "model did not answer"
				s.logger.Warn("session failed", "error", event.Error)
			case core.EventCancelled:
				status = core.StatusCancelled
			case core.EventSuperseded:
				status = core.StatusSuperseded
			case core.EventExpired:
				status = core.StatusExpired
			case core.EventInteraction:
				if !timer.Stop() {
					<-timer.C
				}
				timer.Reset(s.options.ReplyTimeout)
				emit(eventFrom(event))
				continue
			}
			emit(eventFrom(event))
		case outcome, ok := <-observations:
			if !ok {
				observations = nil
				continue
			}
			emit(Event{Kind: "tool_result", ToolName: querytool.Name, Outcome: &outcome})
		case <-timer.C:
			_ = service.Stop(context.WithoutCancel(ctx), session.ID)
			return core.StatusCancelled, "timeout", strings.TrimSpace(text.String())
		case <-ctx.Done():
			_ = service.Stop(context.WithoutCancel(ctx), session.ID)
			return core.StatusCancelled, "client disconnected", strings.TrimSpace(text.String())
		}
	}
}
