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

	loaded, err := catalog.Load(ctx, pool)
	if err != nil {
		t.Fatalf("catalog: %v", err)
	}

	var headers []string
	for _, line := range strings.Split(loaded.Schema, "\n") {
		if strings.HasPrefix(line, "schema ") {
			headers = append(headers, line)
		}
	}
	if len(headers) != 1 || headers[0] != "schema api" {
		t.Fatalf("описание схемы для модели содержит лишние схемы: %v", headers)
	}
	for key := range loaded.Relations {
		if !strings.HasPrefix(key, "api.") {
			t.Fatalf("валидатору отдано отношение вне витрины: %s", key)
		}
	}
}
