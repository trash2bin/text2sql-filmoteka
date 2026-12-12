package catalog_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"safe-text2sql/internal/catalog"
	"safe-text2sql/internal/config"
)

// Модели показывается только витрина: имена базовых таблиц и журнала в описании
// схемы выдали бы объекты, к которым доступа нет.
func TestSchemaShowsOnlyAPI(t *testing.T) {
	settings, err := config.Load()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	if os.Getenv("REQUIRE_STAND") != "1" && os.Getenv("DATABASE_AGENT_DSN") == "" {
		t.Skip("DATABASE_AGENT_DSN is empty")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, settings.AgentDSN)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)

	loaded, err := catalog.Load(ctx, pool, settings.ViewSchema())
	if err != nil {
		t.Fatalf("catalog: %v", err)
	}

	var headers []string
	for _, line := range strings.Split(loaded.Schema, "\n") {
		if strings.HasPrefix(line, "schema ") {
			headers = append(headers, line)
		}
	}
	if len(headers) != 1 || headers[0] != "schema "+settings.ViewSchema() {
		t.Fatalf("описание схемы для модели содержит лишние схемы: %v", headers)
	}
	for key := range loaded.Relations {
		if !strings.HasPrefix(key, "api.") {
			t.Fatalf("валидатору отдано отношение вне витрины: %s", key)
		}
	}

	// Тип перечисления печатается со схемой, поэтому имя базовой схемы проверяется
	// по всему тексту, а не только по заголовкам.
	if strings.Contains(loaded.Schema, "filmoteka") {
		t.Fatalf("в описании схемы есть имя базовой схемы:\n%s", loaded.Schema)
	}
	if strings.Contains(loaded.Schema, ".watch_status") {
		t.Fatalf("тип пришёл с квалификатором схемы:\n%s", loaded.Schema)
	}

	// Внешние ключи переносятся на представления: подсказка нужна модели, а имена
	// базовых таблиц в ней не появляются.
	references := 0
	for _, line := range strings.Split(loaded.Schema, "\n") {
		if !strings.Contains(line, " references ") {
			continue
		}
		references++
		target := line[strings.Index(line, " references ")+len(" references "):]
		target = target[:strings.Index(target, "(")]
		if !strings.HasPrefix(target, "api.") {
			t.Fatalf("внешний ключ ссылается не на витрину: %s", line)
		}
		if _, ok := loaded.Relations[target]; !ok {
			t.Fatalf("внешний ключ ссылается на неизвестное представление: %s", line)
		}
	}
	if references == 0 {
		t.Fatal("внешние ключи не попали в описание схемы")
	}
}
