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
	"safe-text2sql/internal/exec"
	"safe-text2sql/internal/guard"
	"safe-text2sql/internal/query"
	"safe-text2sql/internal/showcase"
)

// dialogCookie адресует разговор: значение cookie — он же владелец диалога для ядра.
const dialogCookie = "dialog"

// прямой ответ БД для сравнения с ответами модели. Тот же путь исполнения, что и у проверенного SQL.
const filmsQuery = `SELECT film_id, title, release_year, duration_min, age_rating
FROM api.films ORDER BY film_id`

type Server struct {
	service  *query.Service
	runner   *exec.Runner
	audit    *audit.Writer
	showcase *showcase.Reader
	static   string
	logger   *slog.Logger
}

type Options struct {
	Service  *query.Service
	Runner   *exec.Runner
	Audit    *audit.Writer
	Showcase *showcase.Reader
	Static   string
	Logger   *slog.Logger
}

func New(options Options) (*Server, error) {
	if options.Service == nil || options.Runner == nil || options.Audit == nil ||
		options.Showcase == nil {
		return nil, errors.New("api: service, runner, audit and showcase are required")
	}
	logger := options.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{
		service:  options.Service,
		runner:   options.Runner,
		audit:    options.Audit,
		showcase: options.Showcase,
		static:   options.Static,
		logger:   logger,
	}, nil
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/films", s.handleFilms)
	mux.HandleFunc("GET /api/catalog", s.handleCatalog)
	mux.HandleFunc("GET /api/films/{id}", s.handleFilm)
	mux.HandleFunc("GET /api/collections", s.handleCollections)
	mux.HandleFunc("GET /api/watchlist", s.handleWatchlist)
	mux.HandleFunc("GET /api/reviews", s.handleReviews)
	mux.HandleFunc("GET /api/audit", s.handleAudit)
	mux.HandleFunc("POST /api/ask", s.handleAsk)
	mux.HandleFunc("GET /api/dialog", s.handleDialog)
	mux.HandleFunc("POST /api/dialog", s.handleNewDialog)
	mux.HandleFunc("POST /api/sessions/{id}/reply", s.handleReply)
	mux.HandleFunc("GET /api/runs/{id}", s.handleRun)
	mux.HandleFunc("GET /", s.handleStatic)
	return mux
}

type rowsResponse struct {
	Columns    []string `json:"columns"`
	Rows       [][]any  `json:"rows"`
	RowCount   int      `json:"row_count"`
	Truncated  bool     `json:"truncated"`
	DurationMS int      `json:"duration_ms"`
}

func (s *Server) handleFilms(writer http.ResponseWriter, request *http.Request) {
	result, err := s.runner.Query(request.Context(), filmsQuery)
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
	year, _ := strconv.Atoi(request.URL.Query().Get("year"))
	page, err := s.showcase.Catalog(request.Context(), showcase.Filters{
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
	filmID, err := strconv.Atoi(request.PathValue("id"))
	if err != nil || filmID < 1 {
		writeError(writer, http.StatusBadRequest, "нужен номер фильма")
		return
	}
	card, err := s.showcase.Film(request.Context(), filmID)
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
	collections, err := s.showcase.Collections(request.Context())
	if err != nil {
		s.fail(writer, http.StatusInternalServerError, "коллекции недоступны", err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"collections": collections})
}

func (s *Server) handleWatchlist(writer http.ResponseWriter, request *http.Request) {
	items, err := s.showcase.Watchlist(request.Context())
	if errors.Is(err, showcase.ErrForbidden) {
		writeError(writer, http.StatusForbidden, "список просмотра доступен только в полном профиле")
		return
	}
	if err != nil {
		s.fail(writer, http.StatusInternalServerError, "список просмотра недоступен", err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"watchlist": items})
}

func (s *Server) handleReviews(writer http.ResponseWriter, request *http.Request) {
	filmID, err := strconv.Atoi(request.URL.Query().Get("film_id"))
	if err != nil || filmID < 1 {
		writeError(writer, http.StatusBadRequest, "нужен номер фильма")
		return
	}
	reviews, err := s.showcase.Reviews(request.Context(), filmID)
	if err != nil {
		s.fail(writer, http.StatusInternalServerError, "отзывы недоступны", err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"reviews": reviews})
}

func (s *Server) handleAudit(writer http.ResponseWriter, request *http.Request) {
	limit, _ := strconv.Atoi(request.URL.Query().Get("limit"))
	records, err := s.audit.Recent(request.Context(), limit,
		request.URL.Query().Get("role"), request.URL.Query().Get("dialog"))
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
		writeError(writer, http.StatusBadRequest, "ожидается JSON с question")
		return
	}
	// адрес разговора берётся из cookie: поле в теле не даёт прав и не читается
	dialogID, err := s.service.Dialogue(request.Context(), dialogOf(request))
	if err != nil {
		s.fail(writer, http.StatusInternalServerError, "разговор не открыт", err)
		return
	}
	setDialogCookie(writer, dialogID)

	stream, ok := newStream(writer)
	if !ok {
		writeError(writer, http.StatusInternalServerError, "поток событий недоступен")
		return
	}
	answer, err := s.service.Ask(request.Context(), dialogID, payload.Question, stream.send)
	if err != nil {
		s.logger.Error("ask failed", "error", err)
		stream.send(query.Event{Kind: query.EventError, Error: "запрос не выполнен и не записан в журнал"})
		return
	}
	stream.send(query.Event{Kind: query.EventAnswer, Answer: &answer})
}

// Начинает новый разговор: прежний остаётся в журнале, cookie получает новый адрес.
func (s *Server) handleNewDialog(writer http.ResponseWriter, request *http.Request) {
	dialogID, err := s.service.Dialogue(request.Context(), "")
	if err != nil {
		s.fail(writer, http.StatusInternalServerError, "разговор не открыт", err)
		return
	}
	setDialogCookie(writer, dialogID)
	writeJSON(writer, http.StatusCreated, map[string]string{"dialog_id": dialogID})
}

// Отдаёт адрес текущего разговора: cookie HttpOnly, поэтому фронт узнаёт его здесь.
func (s *Server) handleDialog(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]string{"dialog_id": dialogOf(request)})
}

func dialogOf(request *http.Request) string {
	cookie, err := request.Cookie(dialogCookie)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func setDialogCookie(writer http.ResponseWriter, dialogID string) {
	http.SetCookie(writer, &http.Cookie{
		Name:     dialogCookie,
		Value:    dialogID,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   365 * 24 * 60 * 60,
	})
}

type replyRequest struct {
	Text     string          `json:"text"`
	Answers  []core.Answer   `json:"answers"`
	Payload  json.RawMessage `json:"payload"`
	Declined bool            `json:"declined"`
	Cancel   bool            `json:"cancel"`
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
	reply := core.Reply{
		Text:     payload.Text,
		Answers:  payload.Answers,
		Payload:  payload.Payload,
		Declined: payload.Declined,
		Cancel:   payload.Cancel,
	}
	sessionID := request.PathValue("id")
	if err := s.service.Reply(request.Context(), dialogOf(request), sessionID, reply); err != nil {
		s.logger.Warn("reply failed", "error", err)
		if errors.Is(err, core.ErrInvalidReply) {
			writeError(writer, http.StatusBadRequest, "ответ не подходит к вопросу")
			return
		}
		if errors.Is(err, guard.ErrRejected) {
			writeError(writer, http.StatusBadRequest, "ответ отклонён проверкой ввода")
			return
		}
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
	// опечатка в пути API не должна отдавать страницу фронта
	if clean == "api" || strings.HasPrefix(clean, "api/") {
		http.NotFound(writer, request)
		return
	}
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
