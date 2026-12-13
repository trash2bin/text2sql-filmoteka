package query

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"safe-text2sql/internal/audit"
	"safe-text2sql/internal/guard"
)

// journalTimeout ограничивает запись в журнал: она делается даже после обрыва
// запроса клиентом, но не должна держать обработчик бесконечно.
const journalTimeout = 5 * time.Second

// Модель ответила словами, не обращаясь к базе: приветствие или уточнение в
// разговоре. Это не отказ, поэтому запись журнала отдельного вида.
func (s *Service) answerText(ctx context.Context, dialogID, question, text string, trace []byte, started time.Time) (Answer, error) {
	answer := Answer{
		DialogID:   dialogID,
		Decision:   audit.DecisionAnswered,
		Text:       text,
		Columns:    []string{},
		Rows:       [][]any{},
		DurationMS: int(time.Since(started).Milliseconds()),
	}
	auditID, err := s.write(ctx, audit.Entry{
		Profile:    s.options.AgentRole,
		DialogID:   dialogID,
		Question:   question,
		Decision:   audit.DecisionAnswered,
		DurationMS: answer.DurationMS,
		Trace:      trace,
	}, answer)
	if err != nil {
		return Answer{}, err
	}
	answer.AuditID = auditID
	return answer, nil
}

func (s *Service) refuse(ctx context.Context, dialogID, question, layer, reason string, trace []byte, started time.Time) (Answer, error) {
	answer := Answer{
		DialogID:     dialogID,
		Decision:     audit.DecisionRefused,
		RefusalLayer: layer,
		Reason:       reason,
		Columns:      []string{},
		Rows:         [][]any{},
		DurationMS:   int(time.Since(started).Milliseconds()),
	}
	auditID, err := s.write(ctx, audit.Entry{
		Profile:      s.options.AgentRole,
		DialogID:     dialogID,
		Question:     question,
		Decision:     audit.DecisionRefused,
		RefusalLayer: layer,
		Reason:       reason,
		DurationMS:   answer.DurationMS,
		Trace:        trace,
	}, answer)
	if err != nil {
		return Answer{}, err
	}
	answer.AuditID = auditID
	return answer, nil
}

// Кладёт ответ рядом с записью журнала: история в интерфейсе показывает старый
// прогон тем же видом, что и живой.
func (s *Service) write(ctx context.Context, entry audit.Entry, answer Answer) (int64, error) {
	stored := normalise(answer)
	stored.AuditID = 0
	stored.SessionID = ""
	payload, err := json.Marshal(stored)
	if err != nil {
		return 0, err
	}
	entry.Answer = payload
	// обрыв клиента не отменяет запись: журнал пишется при любом исходе
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), journalTimeout)
	defer cancel()
	return s.options.Audit.Write(writeCtx, entry)
}

func reasonOf(err error) string {
	var rejection *guard.Rejection
	if errors.As(err, &rejection) {
		if rejection.Detail == "" {
			return rejection.Code
		}
		return rejection.Code + ": " + rejection.Detail
	}
	return "input rejected"
}

func Fingerprint(query string) string {
	sum := sha256.Sum256([]byte(query))
	return "sha256:" + hex.EncodeToString(sum[:16])
}
