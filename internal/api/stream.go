package api

import (
	"encoding/json"
	"net/http"

	"safe-text2sql/internal/query"
)

// Пишет кадры серверных событий. Проза в кадре не собирается: фронт получает
// типизированное событие и сам решает, что показать.
type stream struct {
	writer  http.ResponseWriter
	flusher http.Flusher
	failed  bool
}

func newStream(writer http.ResponseWriter) (*stream, bool) {
	flusher, ok := writer.(http.Flusher)
	if !ok {
		return nil, false
	}
	writer.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	writer.Header().Set("Cache-Control", "no-store")
	writer.Header().Set("Connection", "keep-alive")
	writer.Header().Set("X-Accel-Buffering", "no")
	writer.WriteHeader(http.StatusOK)
	flusher.Flush()
	return &stream{writer: writer, flusher: flusher}, true
}

func (s *stream) send(event query.Event) {
	if s.failed {
		return
	}
	payload, err := json.Marshal(event)
	if err != nil {
		return
	}
	if _, err := s.writer.Write([]byte("data: ")); err != nil {
		s.failed = true
		return
	}
	if _, err := s.writer.Write(payload); err != nil {
		s.failed = true
		return
	}
	if _, err := s.writer.Write([]byte("\n\n")); err != nil {
		s.failed = true
		return
	}
	s.flusher.Flush()
}
