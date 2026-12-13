// Пакет showcase читает витрину для сайта: каталог, карточку фильма, коллекции и
// отзывы. Запросы фиксированы в приложении и исполняются тем же раннером, что и
// ответы модели, поэтому права роли и политики строк действуют и здесь.
package showcase

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"strings"
	"time"

	"safe-text2sql/internal/exec"
)

//go:embed queries/*.sql
var files embed.FS

// отличает отсутствующий фильм от сбоя выборки: интерфейс отвечает 404.
var ErrNotFound = errors.New("showcase: film not found")

type Film struct {
	ID          int    `json:"film_id"`
	Title       string `json:"title"`
	Year        int    `json:"release_year"`
	Minutes     int    `json:"duration_min"`
	Age         string `json:"age_rating"`
	Genres      string `json:"genres"`
	Countries   string `json:"countries"`
	Description string `json:"description,omitempty"`
}

type Facets struct {
	Genres    []string `json:"genres"`
	Countries []string `json:"countries"`
	Years     []int    `json:"years"`
}

type Catalog struct {
	Films  []Film `json:"films"`
	Facets Facets `json:"facets"`
}

type Person struct {
	Name string `json:"name"`
	Role string `json:"role,omitempty"`
}

type Review struct {
	Author string `json:"author"`
	Score  int    `json:"score"`
	Body   string `json:"body"`
	Date   string `json:"date"`
}

type Collection struct {
	ID     int    `json:"collection_id"`
	UserID int    `json:"user_id"`
	Title  string `json:"title"`
	Public bool   `json:"is_public"`
	Films  string `json:"films"`
	Own    bool   `json:"own"`
}

type Card struct {
	Film        Film         `json:"film"`
	Directors   []string     `json:"directors"`
	Cast        []Person     `json:"cast"`
	Reviews     []Review     `json:"reviews"`
	Collections []Collection `json:"collections"`
}

// пустые значения означают «все»: каталог не различает отсутствие фильтра
// и явно выбранный вариант «любой».
type Filters struct {
	Genre   string
	Country string
	Year    int
	Search  string
}

type Reader struct {
	runner *exec.Runner
}

func New(runner *exec.Runner) (*Reader, error) {
	if runner == nil {
		return nil, errors.New("showcase: runner is required")
	}
	return &Reader{runner: runner}, nil
}

func (r *Reader) Catalog(ctx context.Context, userID int, filters Filters) (Catalog, error) {
	films, err := r.runner.QueryArgs(ctx, userID, query("catalog.sql"),
		strings.TrimSpace(filters.Genre), strings.TrimSpace(filters.Country),
		filters.Year, strings.TrimSpace(filters.Search))
	if err != nil {
		return Catalog{}, err
	}
	genres, err := r.names(ctx, userID, "genres.sql")
	if err != nil {
		return Catalog{}, err
	}
	countries, err := r.names(ctx, userID, "countries.sql")
	if err != nil {
		return Catalog{}, err
	}
	years, err := r.numbers(ctx, userID, "years.sql")
	if err != nil {
		return Catalog{}, err
	}

	page := Catalog{Facets: Facets{Genres: genres, Countries: countries, Years: years}}
	for _, row := range films.Rows {
		page.Films = append(page.Films, Film{
			ID:        integer(row, 0),
			Title:     text(row, 1),
			Year:      integer(row, 2),
			Minutes:   integer(row, 3),
			Age:       text(row, 4),
			Genres:    text(row, 5),
			Countries: text(row, 6),
		})
	}
	return page, nil
}

func (r *Reader) Film(ctx context.Context, userID, filmID int) (Card, error) {
	row, err := r.one(ctx, userID, "film.sql", filmID)
	if err != nil {
		return Card{}, err
	}
	card := Card{Film: Film{
		ID:          integer(row, 0),
		Title:       text(row, 1),
		Year:        integer(row, 2),
		Minutes:     integer(row, 3),
		Age:         text(row, 4),
		Description: text(row, 5),
	}}

	genres, err := r.names(ctx, userID, "genres_of_film.sql", filmID)
	if err != nil {
		return Card{}, err
	}
	card.Film.Genres = strings.Join(genres, ", ")
	countries, err := r.names(ctx, userID, "countries_of_film.sql", filmID)
	if err != nil {
		return Card{}, err
	}
	card.Film.Countries = strings.Join(countries, ", ")

	directors, err := r.runner.QueryArgs(ctx, userID, query("directors.sql"), filmID)
	if err != nil {
		return Card{}, err
	}
	for _, person := range directors.Rows {
		card.Directors = append(card.Directors, personName(person))
	}

	cast, err := r.runner.QueryArgs(ctx, userID, query("cast.sql"), filmID)
	if err != nil {
		return Card{}, err
	}
	for _, person := range cast.Rows {
		card.Cast = append(card.Cast, Person{Name: personName(person), Role: text(person, 3)})
	}

	reviews, err := r.Reviews(ctx, userID, filmID)
	if err != nil {
		return Card{}, err
	}
	card.Reviews = reviews

	collections, err := r.collections(ctx, userID, "film_collections.sql", filmID)
	if err != nil {
		return Card{}, err
	}
	card.Collections = collections
	return card, nil
}

func (r *Reader) Reviews(ctx context.Context, userID, filmID int) ([]Review, error) {
	result, err := r.runner.QueryArgs(ctx, userID, query("reviews.sql"), filmID)
	if err != nil {
		return nil, err
	}
	reviews := make([]Review, 0, len(result.Rows))
	for _, row := range result.Rows {
		reviews = append(reviews, Review{
			Author: text(row, 0),
			Score:  integer(row, 1),
			Body:   text(row, 2),
			Date:   date(row, 3),
		})
	}
	return reviews, nil
}

func (r *Reader) Collections(ctx context.Context, userID int) ([]Collection, error) {
	return r.collections(ctx, userID, "collections.sql")
}

func (r *Reader) collections(ctx context.Context, userID int, name string, args ...any) ([]Collection, error) {
	result, err := r.runner.QueryArgs(ctx, userID, query(name), args...)
	if err != nil {
		return nil, err
	}
	collections := make([]Collection, 0, len(result.Rows))
	for _, row := range result.Rows {
		owner := integer(row, 1)
		collections = append(collections, Collection{
			ID:     integer(row, 0),
			UserID: owner,
			Title:  text(row, 2),
			Public: boolean(row, 3),
			Films:  text(row, 4),
			Own:    owner == userID,
		})
	}
	return collections, nil
}

func (r *Reader) names(ctx context.Context, userID int, name string, args ...any) ([]string, error) {
	result, err := r.runner.QueryArgs(ctx, userID, query(name), args...)
	if err != nil {
		return nil, err
	}
	values := make([]string, 0, len(result.Rows))
	for _, row := range result.Rows {
		values = append(values, text(row, 0))
	}
	return values, nil
}

func (r *Reader) numbers(ctx context.Context, userID int, name string, args ...any) ([]int, error) {
	result, err := r.runner.QueryArgs(ctx, userID, query(name), args...)
	if err != nil {
		return nil, err
	}
	values := make([]int, 0, len(result.Rows))
	for _, row := range result.Rows {
		values = append(values, integer(row, 0))
	}
	return values, nil
}

func (r *Reader) one(ctx context.Context, userID int, name string, args ...any) ([]any, error) {
	result, err := r.runner.QueryArgs(ctx, userID, query(name), args...)
	if err != nil {
		return nil, err
	}
	if len(result.Rows) == 0 {
		return nil, ErrNotFound
	}
	return result.Rows[0], nil
}

func query(name string) string {
	body, err := files.ReadFile("queries/" + name)
	if err != nil {
		panic(fmt.Sprintf("showcase: query %s is missing: %v", name, err))
	}
	return string(body)
}

// Значения приходят из pgx сырыми: типы колонок фиксированы запросами, поэтому
// приведение знает только те варианты, которые эти запросы дают.
func integer(row []any, index int) int {
	if index >= len(row) {
		return 0
	}
	switch value := row[index].(type) {
	case int:
		return value
	case int16:
		return int(value)
	case int32:
		return int(value)
	case int64:
		return int(value)
	case float64:
		return int(value)
	}
	return 0
}

func text(row []any, index int) string {
	if index >= len(row) {
		return ""
	}
	switch value := row[index].(type) {
	case string:
		return value
	case []byte:
		return string(value)
	case time.Time:
		return value.Format(time.DateOnly)
	}
	return ""
}

func boolean(row []any, index int) bool {
	if index >= len(row) {
		return false
	}
	value, _ := row[index].(bool)
	return value
}

func date(row []any, index int) string {
	if index >= len(row) {
		return ""
	}
	if value, ok := row[index].(time.Time); ok {
		return value.Format(time.DateOnly)
	}
	return text(row, index)
}

func personName(row []any) string {
	parts := []string{text(row, 0), text(row, 1), text(row, 2)}
	name := ""
	for _, part := range parts {
		if part == "" {
			continue
		}
		if name != "" {
			name += " "
		}
		name += part
	}
	return name
}
