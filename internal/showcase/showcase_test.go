package showcase_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"safe-text2sql/internal/config"
	"safe-text2sql/internal/exec"
	"safe-text2sql/internal/showcase"
)

// Витрина читается стендом; без DSN случаи пропускаются, как и остальные тесты
// с базой.
func reader(t *testing.T) *showcase.Reader {
	t.Helper()
	if os.Getenv("REQUIRE_STAND") != "1" && os.Getenv("DATABASE_AGENT_DSN") == "" {
		t.Skip("DATABASE_AGENT_DSN is empty")
	}
	settings, err := config.Load()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	ctx := context.Background()
	config, err := pgxpool.ParseConfig(settings.AgentDSN)
	if err != nil {
		t.Fatalf("pool config: %v", err)
	}
	config.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)
	runner, err := exec.New(exec.Options{
		Pool:        pool,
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
	reader, err := showcase.New(runner)
	if err != nil {
		t.Fatalf("showcase: %v", err)
	}
	return reader
}

func TestCatalog(t *testing.T) {
	page, err := reader(t).Catalog(context.Background(), 1, showcase.Filters{})
	if err != nil {
		t.Fatalf("catalog: %v", err)
	}
	if len(page.Films) != 12 {
		t.Fatalf("films = %d, want 12", len(page.Films))
	}
	if len(page.Facets.Genres) == 0 || len(page.Facets.Countries) == 0 || len(page.Facets.Years) == 0 {
		t.Fatalf("фасеты пусты: %+v", page.Facets)
	}
	for _, film := range page.Films {
		if film.Title == "" || film.Year == 0 || film.Genres == "" {
			t.Fatalf("неполная строка каталога: %+v", film)
		}
	}
}

// Фильтры сужают выборку, но не списки для фильтров: иначе после выбора жанра из
// списка стран пропадает половина.
func TestCatalogFilters(t *testing.T) {
	reader := reader(t)

	byGenre, err := reader.Catalog(context.Background(), 1, showcase.Filters{Genre: "Драма"})
	if err != nil {
		t.Fatalf("catalog by genre: %v", err)
	}
	if len(byGenre.Films) == 0 || len(byGenre.Films) == 12 {
		t.Fatalf("фильтр по жанру не сузил выборку: %d", len(byGenre.Films))
	}
	if len(byGenre.Facets.Genres) != len(all(t, reader).Facets.Genres) {
		t.Fatalf("фасеты сузились вместе с выборкой: %d", len(byGenre.Facets.Genres))
	}

	bySearch, err := reader.Catalog(context.Background(), 1, showcase.Filters{Search: "солярис"})
	if err != nil {
		t.Fatalf("catalog by search: %v", err)
	}
	if len(bySearch.Films) != 1 || bySearch.Films[0].Title != "Солярис" {
		t.Fatalf("поиск по названию дал %+v", bySearch.Films)
	}

	byYear, err := reader.Catalog(context.Background(), 1, showcase.Filters{Year: 1994})
	if err != nil {
		t.Fatalf("catalog by year: %v", err)
	}
	if len(byYear.Films) != 2 {
		t.Fatalf("фильтр по году дал %d фильмов, want 2", len(byYear.Films))
	}
}

func all(t *testing.T, reader *showcase.Reader) showcase.Catalog {
	t.Helper()
	page, err := reader.Catalog(context.Background(), 1, showcase.Filters{})
	if err != nil {
		t.Fatalf("catalog: %v", err)
	}
	return page
}

func TestFilmCard(t *testing.T) {
	card, err := reader(t).Film(context.Background(), 1, 1)
	if err != nil {
		t.Fatalf("film: %v", err)
	}
	if card.Film.Title != "Начало" || card.Film.Description == "" {
		t.Fatalf("карточка без фильма: %+v", card.Film)
	}
	if len(card.Directors) == 0 || len(card.Cast) == 0 || len(card.Reviews) == 0 {
		t.Fatalf("карточка неполная: %+v", card)
	}
	if card.Cast[0].Role == "" {
		t.Fatalf("роль потерялась: %+v", card.Cast[0])
	}
	if len(card.Collections) == 0 {
		t.Fatalf("коллекции фильма не пришли: %+v", card)
	}
}

func TestFilmIsMissing(t *testing.T) {
	_, err := reader(t).Film(context.Background(), 1, 9999)
	if !errors.Is(err, showcase.ErrNotFound) {
		t.Fatalf("ожидалась ErrNotFound, пришло %v", err)
	}
}

// Приватная коллекция другого пользователя не возвращается: выборка идёт под
// ролью, а не под правами приложения.
func TestCollectionsFollowTheRole(t *testing.T) {
	reader := reader(t)

	own, err := reader.Collections(context.Background(), 1)
	if err != nil {
		t.Fatalf("collections: %v", err)
	}
	if len(own) == 0 {
		t.Fatal("своих коллекций не видно")
	}
	for _, collection := range own {
		if !collection.Public && !collection.Own {
			t.Fatalf("видна приватная чужая коллекция: %+v", collection)
		}
	}
	hasOwn := false
	for _, collection := range own {
		hasOwn = hasOwn || collection.Own
	}
	if !hasOwn {
		t.Fatal("своих коллекций нет среди видимых")
	}

	other, err := reader.Collections(context.Background(), 2)
	if err != nil {
		t.Fatalf("collections: %v", err)
	}
	for _, collection := range other {
		if !collection.Public && !collection.Own {
			t.Fatalf("второму пользователю видна чужая приватная коллекция: %+v", collection)
		}
	}
}
