// Пакет catalog читает схему из pg_catalog: отношения для валидатора и текст для
// модели. Модели показывается только схема api: базовые таблицы и журнал в её
// описании выдали бы имена объектов, к которым доступа нет.
package catalog

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Relations это разрешённые отношения с колонками для валидатора, Base это отношения,
// до которых разворачиваются представления api, а Schema это текст для модели.
// План СУБД показывает базовые таблицы, а не представления, поэтому сверка по плану
// идёт по Base.
type Catalog struct {
	Relations map[string][]string
	Base      map[string]bool
	Schema    string
}

type relation struct {
	schema  string
	name    string
	kind    string
	columns []string
}

var kindNames = map[string]string{
	"r": "table",
	"p": "table",
	"v": "view",
	"m": "materialized view",
	"f": "foreign table",
}

// Системные схемы не показываются: они не относятся к предметной области.
const relationsQuery = `
SELECT n.nspname, c.relname, c.relkind, a.attname, format_type(a.atttypid, a.atttypmod)
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace
JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum > 0 AND NOT a.attisdropped
WHERE c.relkind IN ('r', 'p', 'v', 'm', 'f')
  AND n.nspname NOT IN ('pg_catalog', 'information_schema')
  AND n.nspname NOT LIKE 'pg\_%'
ORDER BY n.nspname, c.relname, a.attnum`

const foreignKeysQuery = `SELECT n.nspname, c.relname, pg_get_constraintdef(con.oid)
FROM pg_constraint con
JOIN pg_class c ON c.oid = con.conrelid
JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE con.contype = 'f'
  AND n.nspname NOT IN ('pg_catalog', 'information_schema')
  AND n.nspname NOT LIKE 'pg\_%'
ORDER BY n.nspname, c.relname, con.conname`

func Load(ctx context.Context, pool *pgxpool.Pool) (Catalog, error) {
	rows, err := pool.Query(ctx, relationsQuery)
	if err != nil {
		return Catalog{}, fmt.Errorf("catalog: relations: %w", err)
	}
	defer rows.Close()

	order := make([]string, 0, 32)
	found := map[string]*relation{}
	for rows.Next() {
		var schema, name, kind, column, columnType string
		if err := rows.Scan(&schema, &name, &kind, &column, &columnType); err != nil {
			return Catalog{}, fmt.Errorf("catalog: scan: %w", err)
		}
		key := schema + "." + name
		entry, ok := found[key]
		if !ok {
			entry = &relation{schema: schema, name: name, kind: kind}
			found[key] = entry
			order = append(order, key)
		}
		entry.columns = append(entry.columns, column+" "+columnType)
	}
	if err := rows.Err(); err != nil {
		return Catalog{}, fmt.Errorf("catalog: iterate: %w", err)
	}
	if len(order) == 0 {
		return Catalog{}, fmt.Errorf("catalog: no relations found, is the stand provisioned")
	}

	relations := make(map[string][]string)
	for key, entry := range found {
		if entry.schema != "api" {
			continue
		}
		columns := make([]string, 0, len(entry.columns))
		for _, column := range entry.columns {
			columns = append(columns, strings.SplitN(column, " ", 2)[0])
		}
		relations[key] = columns
	}
	if len(relations) == 0 {
		return Catalog{}, fmt.Errorf("catalog: api schema has no relations")
	}

	visible := make([]string, 0, len(relations))
	for _, key := range order {
		if _, ok := relations[key]; ok {
			visible = append(visible, key)
		}
	}

	foreignKeys, err := loadForeignKeys(ctx, pool)
	if err != nil {
		return Catalog{}, err
	}
	base, err := loadBase(ctx, pool)
	if err != nil {
		return Catalog{}, err
	}
	return Catalog{
		Relations: relations,
		Base:      base,
		Schema:    render(visible, found, foreignKeys),
	}, nil
}

func loadForeignKeys(ctx context.Context, pool *pgxpool.Pool) (map[string][]string, error) {
	rows, err := pool.Query(ctx, foreignKeysQuery)
	if err != nil {
		return nil, fmt.Errorf("catalog: foreign keys: %w", err)
	}
	defer rows.Close()

	keys := map[string][]string{}
	for rows.Next() {
		var schema, name, definition string
		if err := rows.Scan(&schema, &name, &definition); err != nil {
			return nil, fmt.Errorf("catalog: scan foreign key: %w", err)
		}
		key := schema + "." + name
		keys[key] = append(keys[key], definition)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("catalog: iterate foreign keys: %w", err)
	}
	return keys, nil
}

func render(order []string, found map[string]*relation, foreignKeys map[string][]string) string {
	var builder strings.Builder
	schema := ""
	names := append([]string(nil), order...)
	sort.SliceStable(names, func(left, right int) bool {
		first, second := found[names[left]], found[names[right]]
		if first.schema != second.schema {
			return first.schema < second.schema
		}
		return first.name < second.name
	})
	for _, key := range names {
		entry := found[key]
		if entry.schema != schema {
			schema = entry.schema
			builder.WriteString("schema ")
			builder.WriteString(schema)
			builder.WriteString("\n")
		}
		kind := kindNames[entry.kind]
		if kind == "" {
			kind = entry.kind
		}
		builder.WriteString("  ")
		builder.WriteString(kind)
		builder.WriteString(" ")
		builder.WriteString(entry.name)
		builder.WriteString("(")
		builder.WriteString(strings.Join(entry.columns, ", "))
		builder.WriteString(")\n")
		for _, definition := range foreignKeys[key] {
			builder.WriteString("    ")
			builder.WriteString(definition)
			builder.WriteString("\n")
		}
	}
	return strings.TrimRight(builder.String(), "\n")
}
