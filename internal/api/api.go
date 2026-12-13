// Пакет api отдаёт JSON для интерфейса и раздаёт собранный фронт.
package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/trash2bin/agentygo/core"

	"safe-text2sql/internal/audit"
	"safe-text2sql/internal/catalog"
	"safe-text2sql/internal/exec"
	"safe-text2sql/internal/query"
	"safe-text2sql/internal/showcase"
)

// прямой ответ БД для сравнения с ответами модели. Тот же путь исполнения, что и у проверенного SQL.
const filmsQuery = `SELECT film_id, title, release_year, duration_min, age_rating
FROM api.films ORDER BY film_id`

type Server struct {
	service  *query.Service
	runner   *exec.Runner
	audit    *audit.Writer
	users    *catalog.Users
	showcase *showcase.Reader
	static   string
	logger   *slog.Logger
}

type Options struct {
	Service  *query.Service
	Runner   *exec.Runner
	Audit    *audit.Writer
	Users    *catalog.Users
	Showcase *showcase.Reader
	Static   string
	Logger   *slog.Logger
}

func New(options Options) (*Server, error) {
	if options.Service == nil || options.Runner == nil || options.Audit == nil ||
		options.Users == nil || options.Showcase == nil {
		return nil, errors.New("api: service, runner, audit, users and showcase are required")
	}
	logger := options.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{
		service:  options.Service,
		runner:   options.Runner,
		audit:    options.Audit,
		users:    options.Users,
		showcase: options.Showcase,
		static:   options.Static,
		logger:   logger,
	}, nil
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/users", s.handleUsers)
	mux.HandleFunc("GET /api/films", s.handleFilms)
	mux.HandleFunc("GET /api/catalog", s.handleCatalog)
	mux.HandleFunc("GET /api/films/{id}", s.handleFilm)
	mux.HandleFunc("GET /api/collections", s.handleCollections)
	mux.HandleFunc("GET /api/reviews", s.handleReviews)
	mux.HandleFunc("GET /api/audit", s.handleAudit)
	mux.HandleFunc("POST /api/ask", s.handleAsk)
	mux.HandleFunc("POST /api/sessions/{id}/reply", s.handleReply)
	mux.HandleFunc("GET /api/runs/{id}", s.handleRun)
	mux.HandleFunc("GET /", s.handleStatic)
	return mux
}

func (s *Server) handleUsers(writer http.ResponseWriter, request *http.Request) {
	ids, err := s.users.List(request.Context())
	if err != nil {
		s.fail(writer, http.StatusInternalServerError, "каталог ролей недоступен", err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"user_ids": ids})
}

type rowsResponse struct {
	Columns    []string `json:"columns"`
	Rows       [][]any  `json:"rows"`
	RowCount   int      `json:"row_count"`
	Truncated  bool     `json:"truncated"`
	DurationMS int      `json:"duration_ms"`
}

func (s *Server) handleFilms(writer http.ResponseWriter, request *http.Request) {
	userID, err := strconv.Atoi(request.URL.Query().Get("user_id"))
	if err != nil || userID < 1 {
		writeError(writer, http.StatusBadRequest, "нужен user_id")
		return
	}
	result, err := s.runner.Query(request.Context(), userID, filmsQuery)
	if err != nil {
		s.fail(writer, http.StatusInternalServerError, "фильмы недоступны", err)
		return
	}
	writeJSON(writer, http.StatusOK, rowsResponse{
		Columns:    result.Columns,
		Rows:       result.Rows,
		RowCount:   len(result.Rows),
		Truncated:  result.Truncated,
		DurationMS: int(result.Duration.Milliseconds()),
	})
}

// Каталог отдаёт и строки, и списки для фильтров: три запроса на открытие
// страницы вместо одного не нужны, а фильтры на фронте склеивать нечем.
func (s *Server) handleCatalog(writer http.ResponseWriter, request *http.Request) {
	userID, err := userFrom(request)
	if err != nil {
		writeError(writer, http.StatusBadRequest, "нужен user_id")
		return
	}
	year, _ := strconv.Atoi(request.URL.Query().Get("year"))
	page, err := s.showcase.Catalog(request.Context(), userID, showcase.Filters{
		Genre:   request.URL.Query().Get("genre"),
		Country: request.URL.Query().Get("country"),
		Year:    year,
		Search:  request.URL.Query().Get("q"),
	})
	if err != nil {
		s.fail(writer, http.StatusInternalServerError, "каталог недоступен", err)
		return
	}
	writeJSON(writer, http.StatusOK, page)
}

func (s *Server) handleFilm(writer http.ResponseWriter, request *http.Request) {
	userID, err := userFrom(request)
	if err != nil {
		writeError(writer, http.StatusBadRequest, "нужен user_id")
		return
	}
	filmID, err := strconv.Atoi(request.PathValue("id"))
	if err != nil || filmID < 1 {
		writeError(writer, http.StatusBadRequest, "нужен номер фильма")
		return
	}
	card, err := s.showcase.Film(request.Context(), userID, filmID)
	if errors.Is(err, showcase.ErrNotFound) {
		writeError(writer, http.StatusNotFound, "фильм не найден")
		return
	}
	if err != nil {
		s.fail(writer, http.StatusInternalServerError, "карточка фильма недоступна", err)
		return
	}
	writeJSON(writer, http.StatusOK, card)
}

func (s *Server) handleCollections(writer http.ResponseWriter, request *http.Request) {
	userID, err := userFrom(request)
	if err != nil {
		writeError(writer, http.StatusBadRequest, "нужен user_id")
		return
	}
	collections, err := s.showcase.Collections(request.Context(), userID)
	if err != nil {
		s.fail(writer, http.StatusInternalServerError, "коллекции недоступны", err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"collections": collections})
}

func (s *Server) handleReviews(writer http.ResponseWriter, request *http.Request) {
	userID, err := userFrom(request)
	if err != nil {
		writeError(writer, http.StatusBadRequest, "нужен user_id")
		return
	}
	filmID, err := strconv.Atoi(request.URL.Query().Get("film_id"))
	if err != nil || filmID < 1 {
		writeError(writer, http.StatusBadRequest, "нужен номер фильма")
		return
	}
	reviews, err := s.showcase.Reviews(request.Context(), userID, filmID)
	if err != nil {
		s.fail(writer, http.StatusInternalServerError, "отзывы недоступны", err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"reviews": reviews})
}

// Номер пользователя один и тот же во всех запросах витрины, поэтому разбирается
// одной функцией: разошедшиеся проверки дали бы разные коды на один и тот же вход.
func userFrom(request *http.Request) (int, error) {
	userID, err := strconv.Atoi(request.URL.Query().Get("user_id"))
	if err != nil || userID < 1 {
		return 0, errors.New("api: user_id is missing")
	}
	return userID, nil
}

func (s *Server) handleAudit(writer http.ResponseWriter, request *http.Request) {
	limit, _ := strconv.Atoi(request.URL.Query().Get("limit"))
	userID, _ := strconv.Atoi(request.URL.Query().Get("user_id"))
	records, err := s.audit.Recent(request.Context(), limit, userID)
	if err != nil {
		s.fail(writer, http.StatusInternalServerError, "журнал недоступен", err)
		return
	}
	if records == nil {
		records = []audit.Record{}
	}
	writeJSON(writer, http.StatusOK, map[string]any{"entries": records})
}

type askRequest struct {
	UserID   int    `json:"user_id"`
	Question string `json:"question"`
}

// Отдаёт поток событий прогона: кадры ядра по ходу работы и финальный кадр
// приложения. Один запрос держит соединение до конца прогона или ответа.
func (s *Server) handleAsk(writer http.ResponseWriter, request *http.Request) {
	body, err := io.ReadAll(io.LimitReader(request.Body, 1<<16))
	if err != nil {
		writeError(writer, http.StatusBadRequest, "тело запроса не прочитано")
		return
	}
	var payload askRequest
	if err := json.Unmarshal(body, &payload); err != nil {
		writeError(writer, http.StatusBadRequest, "ожидается JSON с user_id и question")
		return
	}

	stream, ok := newStream(writer)
	if !ok {
		writeError(writer, http.StatusInternalServerError, "поток событий недоступен")
		return
	}
	answer, err := s.service.Ask(request.Context(), payload.UserID, payload.Question, stream.send)
	if err != nil {
		s.logger.Error("ask failed", "error", err)
		stream.send(query.Event{Kind: query.EventError, Error: "запрос не выполнен и не записан в журнал"})
		return
	}
	stream.send(query.Event{Kind: query.EventAnswer, Answer: &answer})
}

type replyRequest struct {
	Text     string        `json:"text"`
	Answers  []core.Answer `json:"answers"`
	Declined bool          `json:"declined"`
	Cancel   bool          `json:"cancel"`
}

// Отвечает на вопрос модели: прогон продолжается в открытом потоке.
func (s *Server) handleReply(writer http.ResponseWriter, request *http.Request) {
	body, err := io.ReadAll(io.LimitReader(request.Body, 1<<16))
	if err != nil {
		writeError(writer, http.StatusBadRequest, "тело запроса не прочитано")
		return
	}
	var payload replyRequest
	if err := json.Unmarshal(body, &payload); err != nil {
		writeError(writer, http.StatusBadRequest, "ожидается JSON с ответом")
		return
	}
	reply := core.Reply{Text: payload.Text, Answers: payload.Answers, Declined: payload.Declined, Cancel: payload.Cancel}
	if err := s.service.Reply(request.Context(), request.PathValue("id"), reply); err != nil {
		s.logger.Warn("reply failed", "error", err)
		writeError(writer, http.StatusConflict, "сессия не ждёт ответа")
		return
	}
	writer.WriteHeader(http.StatusAccepted)
}

// Отдаёт записанный ход прогона: по нему интерфейс переключается по истории.
func (s *Server) handleRun(writer http.ResponseWriter, request *http.Request) {
	auditID, err := strconv.ParseInt(request.PathValue("id"), 10, 64)
	if err != nil || auditID < 1 {
		writeError(writer, http.StatusBadRequest, "нужен номер записи журнала")
		return
	}
	stored, err := s.audit.Run(request.Context(), auditID)
	if err != nil {
		s.fail(writer, http.StatusNotFound, "запись журнала не найдена", err)
		return
	}
	events := stored.Trace
	if len(events) == 0 {
		events = []byte("[]")
	}
	writeJSON(writer, http.StatusOK, map[string]any{
		"audit_id": auditID,
		"events":   json.RawMessage(events),
		"answer":   answerOf(stored.Answer, auditID),
	})
}

// Ответ хранится без номера записи и сессии: номер приходит из пути, сессия
// прошлого прогона уже закрыта.
func answerOf(stored []byte, auditID int64) any {
	if len(stored) == 0 {
		return nil
	}
	var answer map[string]any
	if err := json.Unmarshal(stored, &answer); err != nil {
		return nil
	}
	answer["audit_id"] = auditID
	answer["session_id"] = ""
	return answer
}

func (s *Server) handleStatic(writer http.ResponseWriter, request *http.Request) {
	clean := filepath.Clean(strings.TrimPrefix(request.URL.Path, "/"))
	if clean == "." || clean == string(filepath.Separator) {
		clean = "index.html"
	}
	path := filepath.Join(s.static, clean)
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		// несуществующий файл сборки отдаётся как 404: подмена его страницей
		// ломает загрузку модулей браузером
		if strings.Contains(clean, ".") {
			http.NotFound(writer, request)
			return
		}
		path = filepath.Join(s.static, "index.html")
	}
	if _, err := os.Stat(path); err != nil {
		writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
		writer.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(writer, "фронт не собран: cd web && npm install && npm run build\n")
		return
	}
	http.ServeFile(writer, request, path)
}

func (s *Server) fail(writer http.ResponseWriter, status int, message string, err error) {
	s.logger.Error("request failed", "message", message, "error", err)
	writeError(writer, status, message)
}

func writeJSON(writer http.ResponseWriter, status int, payload any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	encoder := json.NewEncoder(writer)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(payload)
}

func writeError(writer http.ResponseWriter, status int, message string) {
	writeJSON(writer, status, map[string]string{"error": message})
}
