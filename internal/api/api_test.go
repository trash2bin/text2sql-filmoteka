package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"safe-text2sql/internal/stand"
)

// Сервер собирается целиком: обработчик без сервиса проверил бы разбор запроса, но
// не то, что витрина читается под ролью.
func server(t *testing.T) http.Handler {
	t.Helper()
	if os.Getenv("REQUIRE_STAND") != "1" && os.Getenv("DATABASE_AGENT_DSN") == "" {
		t.Skip("DATABASE_AGENT_DSN is empty")
	}
	return stand.New(t, stand.Settings(t), nil, false).Server.Handler()
}

func get(t *testing.T, handler http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
	return recorder
}

func TestCatalogHandler(t *testing.T) {
	handler := server(t)

	recorder := get(t, handler, "/api/catalog")
	if recorder.Code != http.StatusOK {
		t.Fatalf("код = %d, тело %s", recorder.Code, recorder.Body.String())
	}
	var page struct {
		Films []struct {
			ID    int    `json:"film_id"`
			Title string `json:"title"`
			Year  int    `json:"release_year"`
		} `json:"films"`
		Facets struct {
			Genres    []string `json:"genres"`
			Countries []string `json:"countries"`
			Years     []int    `json:"years"`
		} `json:"facets"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &page); err != nil {
		t.Fatalf("разбор ответа: %v", err)
	}
	if len(page.Films) != 12 {
		t.Fatalf("фильмов %d, want 12", len(page.Films))
	}
	if len(page.Facets.Genres) == 0 || len(page.Facets.Countries) == 0 || len(page.Facets.Years) == 0 {
		t.Fatalf("фасеты пусты: %+v", page.Facets)
	}

	filtered := get(t, handler, "/api/catalog?genre=%D0%94%D1%80%D0%B0%D0%BC%D0%B0&year=1994")
	if filtered.Code != http.StatusOK {
		t.Fatalf("код = %d", filtered.Code)
	}
	var narrow struct {
		Films []json.RawMessage `json:"films"`
	}
	if err := json.Unmarshal(filtered.Body.Bytes(), &narrow); err != nil {
		t.Fatalf("разбор ответа: %v", err)
	}
	// 1994 год и жанр «Драма»: «Криминальное чтиво» и «Побег из Шоушенка»
	if len(narrow.Films) != 2 {
		t.Fatalf("фильтры дали %d фильмов, want 2", len(narrow.Films))
	}

	// пустая выборка — пустой список: null ломает разбор на клиенте
	blank := get(t, handler, "/api/catalog?q=%D0%B7%D0%B7%D0%B7")
	if blank.Code != http.StatusOK {
		t.Fatalf("код = %d", blank.Code)
	}
	var none struct {
		Films []json.RawMessage `json:"films"`
	}
	if err := json.Unmarshal(blank.Body.Bytes(), &none); err != nil {
		t.Fatalf("разбор ответа: %v", err)
	}
	if none.Films == nil {
		t.Fatalf("пустая выборка отдана как null: %s", blank.Body.String())
	}
}

func TestFilmHandler(t *testing.T) {
	handler := server(t)

	recorder := get(t, handler, "/api/films/1")
	if recorder.Code != http.StatusOK {
		t.Fatalf("код = %d, тело %s", recorder.Code, recorder.Body.String())
	}
	var card struct {
		Film struct {
			Title string `json:"title"`
		} `json:"film"`
		Directors   []string                      `json:"directors"`
		Cast        []struct{ Name, Role string } `json:"cast"`
		Reviews     []struct{ Author string }     `json:"reviews"`
		Collections []struct{ Title string }      `json:"collections"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &card); err != nil {
		t.Fatalf("разбор ответа: %v", err)
	}
	if card.Film.Title != "Начало" {
		t.Fatalf("фильм = %q", card.Film.Title)
	}
	if len(card.Directors) == 0 || len(card.Cast) == 0 || len(card.Reviews) == 0 {
		t.Fatalf("карточка неполная: %+v", card)
	}

	missing := get(t, handler, "/api/films/9999")
	if missing.Code != http.StatusNotFound {
		t.Fatalf("код = %d, want 404", missing.Code)
	}
}

func TestCollectionsAndReviewsHandlers(t *testing.T) {
	handler := server(t)

	collections := get(t, handler, "/api/collections")
	if collections.Code != http.StatusOK {
		t.Fatalf("код = %d, тело %s", collections.Code, collections.Body.String())
	}
	var list struct {
		Collections []struct {
			Title  string `json:"title"`
			Author string `json:"author"`
			Public bool   `json:"is_public"`
		} `json:"collections"`
	}
	if err := json.Unmarshal(collections.Body.Bytes(), &list); err != nil {
		t.Fatalf("разбор ответа: %v", err)
	}
	if len(list.Collections) == 0 {
		t.Fatal("коллекции не пришли")
	}
	for _, collection := range list.Collections {
		if !collection.Public {
			t.Fatalf("видна приватная коллекция: %+v", collection)
		}
		if collection.Author == "" {
			t.Fatalf("у коллекции нет автора: %+v", collection)
		}
	}

	reviews := get(t, handler, "/api/reviews?film_id=1")
	if reviews.Code != http.StatusOK {
		t.Fatalf("код = %d, тело %s", reviews.Code, reviews.Body.String())
	}
	var body struct {
		Reviews []struct {
			Author string `json:"author"`
			Score  int    `json:"score"`
			Date   string `json:"date"`
		} `json:"reviews"`
	}
	if err := json.Unmarshal(reviews.Body.Bytes(), &body); err != nil {
		t.Fatalf("разбор ответа: %v", err)
	}
	if len(body.Reviews) == 0 || body.Reviews[0].Author == "" || body.Reviews[0].Date == "" {
		t.Fatalf("отзывы неполные: %+v", body.Reviews)
	}
}

// Пользователя в запросе больше нет: витрина отвечает без него, а лишний параметр
// ничего не меняет.
func TestShowcaseNeedsNoUser(t *testing.T) {
	handler := server(t)

	for _, path := range []string{"/api/catalog", "/api/films/1", "/api/collections", "/api/reviews?film_id=1"} {
		recorder := get(t, handler, path)
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s: код = %d, want 200 (тело %s)", path, recorder.Code, recorder.Body.String())
		}
	}

	users := get(t, handler, "/api/users")
	if users.Code != http.StatusNotFound {
		t.Fatalf("/api/users: код = %d, want 404", users.Code)
	}
}

// Класс ошибки СУБД остаётся в журнале: наружу уходит текст про действие
// пользователя, иначе защита рассказывает о схеме всем подряд.
func TestFailureTextHidesDatabaseDetails(t *testing.T) {
	handler := server(t)

	// год за пределом integer: СУБД отказывает в приведении, обработчик отвечает 500
	recorder := get(t, handler, "/api/catalog?year=2147483648")
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("код = %d, want 500 (тело %s)", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	for _, leak := range []string{"22003", "out of range", "pg_", "SQL", "catalog.sql"} {
		if strings.Contains(body, leak) {
			t.Fatalf("тело ошибки выдало %q: %s", leak, body)
		}
	}
}
