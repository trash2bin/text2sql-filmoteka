// Пакет catalog читает схему из pg_catalog: отношения для валидатора и текст для
// модели. Модели показывается только схема api: базовые таблицы и журнал в её
// описании выдали бы имена объектов, к которым доступа нет.
package catalog

import (
	"context"
	_ "embed"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed queries/relations.sql
var relationsQuery string

//go:embed queries/foreign_keys.sql
var foreignKeysQuery string

// Relations это разрешённые отношения с колонками для валидатора, Base это отношения,
// до которых разворачиваются представления api, а Schema это текст для модели.
// План СУБД показывает базовые таблицы, а не представления, поэтому сверка по плану идёт по Base.
type Catalog struct {
	Relations map[string][]string
	Base      map[string]bool
	Schema    string
}

// relation одно отношение каталога: имя с колонками для валидатора и «колонка тип»
// для текста модели.
type relation struct {
	schema  string
	name    string
	kind    string
	columns []string
	typed   []string
}

// foreignKey связь базовой таблицы, перенесённая на витрину: колонка источника,
// имя таблицы цели и колонка цели.
type foreignKey struct {
	column       string
	targetTable  string
	targetColumn string
}

// schema три взгляда на каталог, собранные один раз: что видит валидатор, что видит
// план и что видит модель. Держит их вместе, чтобы перенос ключей и рендер текста
// не таскали по словарю в каждом аргументе.
type schema struct {
	schema    string
	relations map[string][]string
	base      map[string]bool
	keys      map[string][]foreignKey
	found     map[string]*relation
	order     []string
}

var kindNames = map[string]string{
	"r": "table",
	"p": "table",
	"v": "view",
	"m": "materialized view",
	"f": "foreign table",
}

func Load(ctx context.Context, pool *pgxpool.Pool, viewSchema string) (Catalog, error) {
	loaded, err := readRelations(ctx, pool, viewSchema)
	if err != nil {
		return Catalog{}, err
	}
	base, err := loadBase(ctx, pool, viewSchema)
	if err != nil {
		return Catalog{}, err
	}
	keys, err := loadForeignKeys(ctx, pool, base)
	if err != nil {
		return Catalog{}, err
	}
	loaded.base = base
	loaded.keys = keys
	return Catalog{
		Relations: loaded.relations,
		Base:      base,
		Schema:    loaded.text(),
	}, nil
}

func readRelations(ctx context.Context, pool *pgxpool.Pool, viewSchema string) (*schema, error) {
	rows, err := pool.Query(ctx, relationsQuery)
	if err != nil {
		return nil, fmt.Errorf("catalog: relations: %w", err)
	}
	defer rows.Close()

	loaded := &schema{schema: viewSchema, found: map[string]*relation{}, relations: map[string][]string{}}
	for rows.Next() {
		var schema, name, kind, column, columnType string
		if err := rows.Scan(&schema, &name, &kind, &column, &columnType); err != nil {
			return nil, fmt.Errorf("catalog: scan: %w", err)
		}
		key := schema + "." + name
		entry, ok := loaded.found[key]
		if !ok {
			entry = &relation{schema: schema, name: name, kind: kind}
			loaded.found[key] = entry
			loaded.order = append(loaded.order, key)
		}
		entry.columns = append(entry.columns, column)
		entry.typed = append(entry.typed, column+" "+unqualifyType(columnType, viewSchema))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("catalog: iterate: %w", err)
	}
	if len(loaded.order) == 0 {
		return nil, fmt.Errorf("catalog: no relations found, is the stand provisioned")
	}
	for key, entry := range loaded.found {
		if entry.schema == viewSchema {
			loaded.relations[key] = entry.columns
		}
	}
	if len(loaded.relations) == 0 {
		return nil, fmt.Errorf("catalog: schema %q has no relations", viewSchema)
	}
	return loaded, nil
}

// format_type печатает схему у типов вне search_path, поэтому перечисление из
// базовой таблицы приходит как filmoteka.watch_status. Имя схемы за витриной в
// тексте для модели это карта базы, квалификатор снимается.
func unqualifyType(name, viewSchema string) string {
	dot := strings.Index(name, ".")
	if dot <= 0 {
		return name
	}
	schema := name[:dot]
	if schema == "pg_catalog" || schema == viewSchema {
		return name
	}
	for _, symbol := range schema {
		if symbol != '_' && (symbol < 'a' || symbol > 'z') && (symbol < '0' || symbol > '9') {
			return name
		}
	}
	return name[dot+1:]
}

func loadForeignKeys(ctx context.Context, pool *pgxpool.Pool, base map[string]bool) (map[string][]foreignKey, error) {
	rows, err := pool.Query(ctx, foreignKeysQuery)
	if err != nil {
		return nil, fmt.Errorf("catalog: foreign keys: %w", err)
	}
	defer rows.Close()

	// Ключи нужны только для таблиц, которые читает витрина, и ищутся по имени
	// таблицы: представление называется так же, как таблица под ним.
	keys := map[string][]foreignKey{}
	for rows.Next() {
		var sourceSchema, sourceName, column string
		var targetSchema, targetName, targetColumn string
		if err := rows.Scan(&sourceSchema, &sourceName, &column, &targetSchema, &targetName, &targetColumn); err != nil {
			return nil, fmt.Errorf("catalog: scan foreign key: %w", err)
		}
		if !base[sourceSchema+"."+sourceName] {
			continue
		}
		keys[sourceName] = append(keys[sourceName], foreignKey{
			column:       column,
			targetTable:  targetName,
			targetColumn: targetColumn,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("catalog: iterate foreign keys: %w", err)
	}
	return keys, nil
}

func (s *schema) hasColumn(view, column string) bool {
	for _, name := range s.relations[view] {
		if name == column {
			return true
		}
	}
	return false
}

// foreignKeysFor переносит ключи таблицы на представление с тем же именем.
// Связь попадает в текст, только если обе её колонки есть в витрине: иначе
// подсказка была бы догадкой.
func (s *schema) foreignKeysFor(view string) []string {
	name := view[strings.Index(view, ".")+1:]
	lines := make([]string, 0, len(s.keys[name]))
	for _, key := range s.keys[name] {
		target := s.schema + "." + key.targetTable
		if !s.hasColumn(view, key.column) || !s.hasColumn(target, key.targetColumn) {
			continue
		}
		lines = append(lines, key.column+" references "+target+"("+key.targetColumn+")")
	}
	return lines
}

func (s *schema) text() string {
	visible := make([]string, 0, len(s.relations))
	for _, key := range s.order {
		if _, ok := s.relations[key]; ok {
			visible = append(visible, key)
		}
	}
	sort.SliceStable(visible, func(left, right int) bool {
		return visible[left] < visible[right]
	})

	var builder strings.Builder
	builder.WriteString("schema " + s.schema + "\n")
	for _, key := range visible {
		entry := s.found[key]
		kind := kindNames[entry.kind]
		if kind == "" {
			kind = entry.kind
		}
		builder.WriteString("  " + kind + " " + entry.name + "(")
		builder.WriteString(strings.Join(entry.typed, ", "))
		builder.WriteString(")\n")
		for _, line := range s.foreignKeysFor(key) {
			builder.WriteString("    " + line + "\n")
		}
	}
	return strings.TrimSuffix(builder.String(), "\n")
}
