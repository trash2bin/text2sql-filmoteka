package sqlguard

import (
	"errors"
	"strings"
	"testing"
)

var testCatalog = map[string][]string{
	"api.films":       {"film_id", "title", "release_year", "duration_min", "age_rating", "description"},
	"api.reviews":     {"review_id", "film_id", "user_id", "score", "body", "created_at"},
	"api.users":       {"user_id", "nickname", "registered_at"},
	"api.collections": {"collection_id", "user_id", "title", "is_public", "created_at"},
}

func newGuard(t *testing.T) *Guard {
	t.Helper()
	guard, err := New(testCatalog, DefaultFunctions, DefaultOperators, DefaultTypes, 100)
	if err != nil {
		t.Fatalf("new guard: %v", err)
	}
	return guard
}

func TestAllows(t *testing.T) {
	cases := []struct {
		name string
		sql  string
		want string
	}{
		{
			name: "простой выбор",
			sql:  "SELECT title FROM api.films",
			want: "SELECT title FROM api.films LIMIT 100",
		},
		{
			name: "пользовательский limit меньше потолка",
			sql:  "SELECT title FROM api.films LIMIT 5",
			want: "SELECT title FROM api.films LIMIT 5",
		},
		{
			name: "limit больше потолка урезается",
			sql:  "SELECT title FROM api.films LIMIT 100000",
			want: "SELECT title FROM api.films LIMIT 100",
		},
		{
			name: "выражение в limit заменяется потолком",
			sql:  "SELECT title FROM api.films LIMIT (SELECT 5)",
			want: "SELECT title FROM api.films LIMIT 100",
		},
		{
			name: "DISTINCT без ON",
			sql:  "SELECT DISTINCT age_rating FROM api.films",
			want: "SELECT DISTINCT age_rating FROM api.films LIMIT 100",
		},
		{
			name: "CTE по списку колонок",
			sql:  "WITH t AS (SELECT film_id, title FROM api.films) SELECT title FROM t",
			want: "WITH t AS (SELECT film_id, title FROM api.films) SELECT title FROM t LIMIT 100",
		},
		{
			name: "CTE со звёздочкой и агрегатом",
			sql:  "WITH t AS (SELECT count(*) FROM api.films) SELECT * FROM t",
			want: "WITH t AS (SELECT count(*) FROM api.films) SELECT * FROM t LIMIT 100",
		},
		{
			name: "два CTE по цепочке",
			sql:  "WITH a AS (SELECT film_id FROM api.films), b AS (SELECT film_id FROM a) SELECT film_id FROM b",
			want: "WITH a AS (SELECT film_id FROM api.films), b AS (SELECT film_id FROM a) SELECT film_id FROM b LIMIT 100",
		},
		{
			name: "CTE с переименованием колонок",
			sql:  "WITH t (id) AS (SELECT film_id FROM api.films) SELECT id FROM t",
			want: "WITH t(id) AS (SELECT film_id FROM api.films) SELECT id FROM t LIMIT 100",
		},
		{
			name: "CTE переименовывает только перечисленные колонки",
			sql:  "WITH t(a) AS (SELECT film_id, title FROM api.films) SELECT a, title FROM t",
			want: "WITH t(a) AS (SELECT film_id, title FROM api.films) SELECT a, title FROM t LIMIT 100",
		},
		{
			name: "звёздочка в CTE отдаёт колонки отношения",
			sql:  "WITH t AS (SELECT * FROM api.films) SELECT title FROM t",
			want: "WITH t AS (SELECT * FROM api.films) SELECT title FROM t LIMIT 100",
		},
		{
			name: "выражение без псевдонима даёт колонку с именем заглушки",
			sql:  "WITH t AS (SELECT count(*) + 1 FROM api.films) SELECT \"?column?\" FROM t",
			want: "WITH t AS (SELECT count(*) + 1 FROM api.films) SELECT \"?column?\" FROM t LIMIT 100",
		},
		{
			name: "звёздочка по соединению с USING",
			sql:  "WITH t AS (SELECT * FROM api.films f JOIN api.reviews r USING (film_id)) SELECT film_id, score FROM t",
			want: "WITH t AS (SELECT * FROM api.films f JOIN api.reviews r USING (film_id)) SELECT film_id, score FROM t LIMIT 100",
		},
		{
			name: "вложенный WITH видит предыдущий CTE",
			sql:  "WITH a AS (SELECT 1 AS x), b AS (WITH c AS (SELECT x FROM a) SELECT x FROM c) SELECT x FROM b",
			want: "WITH a AS (SELECT 1 AS x), b AS (WITH c AS (SELECT x FROM a) SELECT x FROM c) SELECT x FROM b LIMIT 100",
		},
		{
			name: "CTE в FROM внутреннего блока",
			sql:  "WITH t AS (SELECT film_id FROM api.films) SELECT * FROM api.reviews r WHERE EXISTS (SELECT 1 FROM t WHERE t.film_id = r.film_id)",
			want: "WITH t AS (SELECT film_id FROM api.films) SELECT * FROM api.reviews r WHERE EXISTS (SELECT 1 FROM t WHERE t.film_id = r.film_id) LIMIT 100",
		},
		{
			name: "оконная функция по группе",
			sql:  "SELECT title, row_number() OVER (PARTITION BY age_rating ORDER BY title) FROM api.films",
			want: "SELECT title, row_number() OVER (PARTITION BY age_rating ORDER BY title) FROM api.films LIMIT 100",
		},
		{
			name: "топ-N в группе",
			sql: "SELECT title FROM (SELECT title, row_number() OVER (PARTITION BY age_rating " +
				"ORDER BY release_year DESC) AS rn FROM api.films) x WHERE rn <= 3",
			want: "SELECT title FROM (SELECT title, row_number() OVER (PARTITION BY age_rating " +
				"ORDER BY release_year DESC) AS rn FROM api.films) x WHERE rn <= 3 LIMIT 100",
		},
		{
			name: "именованное окно",
			sql:  "SELECT sum(score) OVER w FROM api.reviews WINDOW w AS (PARTITION BY user_id)",
			want: "SELECT sum(score) OVER w FROM api.reviews WINDOW w AS (PARTITION BY user_id) LIMIT 100",
		},
		{
			name: "EXISTS с корреляцией",
			sql:  "SELECT title FROM api.films f WHERE EXISTS (SELECT 1 FROM api.reviews r WHERE r.film_id = f.film_id)",
			want: "SELECT title FROM api.films f WHERE EXISTS (SELECT 1 FROM api.reviews r WHERE r.film_id = f.film_id) LIMIT 100",
		},
		{
			name: "IN с подзапросом",
			sql:  "SELECT title FROM api.films WHERE film_id IN (SELECT film_id FROM api.reviews)",
			want: "SELECT title FROM api.films WHERE film_id IN (SELECT film_id FROM api.reviews) LIMIT 100",
		},
		{
			name: "подзапрос в FROM",
			sql:  "SELECT * FROM (SELECT title FROM api.films) x",
			want: "SELECT * FROM (SELECT title FROM api.films) x LIMIT 100",
		},
		{
			name: "скалярный подзапрос в списке",
			sql:  "SELECT (SELECT max(score) FROM api.reviews) AS best FROM api.films",
			want: "SELECT (SELECT max(score) FROM api.reviews) AS best FROM api.films LIMIT 100",
		},
		{
			name: "объединение",
			sql:  "SELECT title FROM api.films UNION SELECT nickname FROM api.users",
			want: "SELECT title FROM api.films UNION SELECT nickname FROM api.users LIMIT 100",
		},
		{
			name: "пересечение и разность",
			sql:  "SELECT title FROM api.films INTERSECT SELECT nickname FROM api.users",
			want: "SELECT title FROM api.films INTERSECT SELECT nickname FROM api.users LIMIT 100",
		},
		{
			name: "потолок на объединении, а не на ветви",
			sql:  "SELECT title FROM api.films UNION ALL SELECT nickname FROM api.users LIMIT 5",
			want: "SELECT title FROM api.films UNION ALL SELECT nickname FROM api.users LIMIT 5",
		},
		{
			name: "ряд значений с литеральными границами",
			sql:  "SELECT y.year FROM generate_series(2010, 2024) AS y(year)",
			want: "SELECT y.year FROM generate_series(2010, 2024) y(year) LIMIT 100",
		},
		{
			name: "ряд на самом потолке",
			sql:  "SELECT * FROM generate_series(1, 100) AS g",
			want: "SELECT * FROM generate_series(1, 100) g LIMIT 100",
		},
		{
			name: "ряд с отрицательной границей",
			sql:  "SELECT * FROM generate_series(-5, 5) AS g",
			want: "SELECT * FROM generate_series(-5, 5) g LIMIT 100",
		},
		{
			name: "ряд с литеральным шагом",
			sql:  "SELECT * FROM generate_series(1, 5, 2) AS g",
			want: "SELECT * FROM generate_series(1, 5, 2) g LIMIT 100",
		},
		{
			name: "колонка ряда под псевдонимом",
			sql:  "SELECT g FROM generate_series(1, 3) AS g",
			want: "SELECT g FROM generate_series(1, 3) g LIMIT 100",
		},
		{
			name: "колонка ряда без псевдонима",
			sql:  "SELECT generate_series FROM generate_series(1, 3)",
			want: "SELECT generate_series FROM generate_series(1, 3) LIMIT 100",
		},
		{
			name: "колонка ряда с номером строки",
			sql:  "SELECT g, ordinality FROM generate_series(1, 3) WITH ORDINALITY AS g",
			want: "SELECT g, ordinality FROM generate_series(1, 3) WITH ORDINALITY g LIMIT 100",
		},
		{
			name: "сортировка списка значений по своей колонке",
			sql:  "VALUES (2, 'b'), (1, 'a') ORDER BY column1",
			want: "VALUES (2, 'b'), (1, 'a') ORDER BY column1 LIMIT 100",
		},
		{
			name: "предел в ноль строк",
			sql:  "SELECT title FROM api.films LIMIT 0",
			want: "SELECT title FROM api.films LIMIT 0",
		},
		{
			name: "колонка списка значений",
			sql:  "SELECT v.column1 FROM (VALUES (1, 2)) v",
			want: "SELECT v.column1 FROM (VALUES (1, 2)) v LIMIT 100",
		},
		{
			name: "звёздочка по списку значений",
			sql:  "SELECT * FROM (VALUES (1, 2)) v",
			want: "SELECT * FROM (VALUES (1, 2)) v LIMIT 100",
		},
		{
			name: "номер строки ряда",
			sql:  "SELECT ordinality FROM generate_series(1, 3) WITH ORDINALITY AS g",
			want: "SELECT ordinality FROM generate_series(1, 3) WITH ORDINALITY g LIMIT 100",
		},
		{
			name: "несколько функций в ROWS FROM",
			sql:  "SELECT * FROM ROWS FROM (generate_series(1, 3), generate_series(1, 3)) AS g(a, b)",
			want: "SELECT * FROM ROWS FROM (generate_series(1, 3) , generate_series(1, 3) ) g(a, b) LIMIT 100",
		},
		{
			name: "ряд в списке выборки",
			sql:  "SELECT generate_series(1, 5)",
			want: "SELECT generate_series(1, 5) LIMIT 100",
		},
		{
			name: "звёздочка",
			sql:  "SELECT * FROM api.films",
			want: "SELECT * FROM api.films LIMIT 100",
		},
		{
			name: "звёздочка по алиасу",
			sql:  "SELECT f.* FROM api.films f",
			want: "SELECT f.* FROM api.films f LIMIT 100",
		},
		{
			name: "звёздочка по имени представления",
			sql:  "SELECT api.films.* FROM api.films",
			want: "SELECT api.films.* FROM api.films LIMIT 100",
		},
		{
			name: "проверка на истину",
			sql:  "SELECT title FROM api.collections WHERE is_public IS TRUE",
			want: "SELECT title FROM api.collections WHERE is_public IS TRUE LIMIT 100",
		},
		{
			name: "сравнение кортежей",
			sql:  "SELECT review_id FROM api.reviews WHERE (review_id, score) > (1, 5)",
			want: "SELECT review_id FROM api.reviews WHERE (review_id, score) > (1, 5) LIMIT 100",
		},
		{
			name: "функция времени без вызова",
			sql:  "SELECT review_id FROM api.reviews WHERE created_at < CURRENT_TIMESTAMP",
			want: "SELECT review_id FROM api.reviews WHERE created_at < current_timestamp LIMIT 100",
		},
		{
			name: "приведение к обычному типу",
			sql:  "SELECT score::numeric FROM api.reviews",
			want: "SELECT score::numeric FROM api.reviews LIMIT 100",
		},
		{
			name: "операторы сравнения и конкатенации",
			sql:  "SELECT title || '!' FROM api.films WHERE title LIKE 'A%' AND release_year >= 2000",
			want: "SELECT title || '!' FROM api.films WHERE title LIKE 'A%' AND release_year >= 2000 LIMIT 100",
		},
		{
			name: "проверка видимости коллекции в подзапросе",
			sql:  "SELECT title FROM api.collections WHERE is_public OR title IN (SELECT title FROM api.collections WHERE is_public)",
			want: "SELECT title FROM api.collections WHERE is_public OR title IN (SELECT title FROM api.collections WHERE is_public) LIMIT 100",
		},
		{
			name: "рамка окна",
			sql: "SELECT sum(score) OVER (PARTITION BY user_id ORDER BY created_at " +
				"ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) FROM api.reviews",
			want: "SELECT sum(score) OVER (PARTITION BY user_id ORDER BY created_at " +
				"ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) FROM api.reviews LIMIT 100",
		},
		{
			name: "именованное окно с добавленной сортировкой",
			sql:  "SELECT row_number() OVER (w ORDER BY title) FROM api.films WINDOW w AS (PARTITION BY age_rating)",
			want: "SELECT row_number() OVER (w ORDER BY title) FROM api.films WINDOW w AS (PARTITION BY age_rating) LIMIT 100",
		},
		{
			name: "сортировка объединения по номеру",
			sql:  "SELECT title FROM api.films UNION SELECT nickname FROM api.users ORDER BY 1",
			want: "SELECT title FROM api.films UNION SELECT nickname FROM api.users ORDER BY 1 LIMIT 100",
		},
		{
			name: "сортировка объединения по псевдониму первой ветви",
			sql:  "SELECT title AS x FROM api.films UNION SELECT nickname FROM api.users ORDER BY x",
			want: "SELECT title AS x FROM api.films UNION SELECT nickname FROM api.users ORDER BY x LIMIT 100",
		},
		{
			name: "объединение внутри IN",
			sql:  "SELECT * FROM api.films WHERE release_year IN (SELECT release_year FROM api.films UNION SELECT film_id FROM api.reviews)",
			want: "SELECT * FROM api.films WHERE release_year IN (SELECT release_year FROM api.films UNION SELECT film_id FROM api.reviews) LIMIT 100",
		},
		{
			name: "потолок корня не трогает LIMIT в теле CTE",
			sql:  "WITH t AS (SELECT title FROM api.films LIMIT 5) SELECT * FROM t",
			want: "WITH t AS (SELECT title FROM api.films LIMIT 5) SELECT * FROM t LIMIT 100",
		},
		{
			name: "LIMIT ALL заменяется потолком",
			sql:  "SELECT title FROM api.films LIMIT ALL",
			want: "SELECT title FROM api.films LIMIT 100",
		},
		{
			name: "FETCH FIRST нормализуется в LIMIT",
			sql:  "SELECT title FROM api.films FETCH FIRST 5 ROWS ONLY",
			want: "SELECT title FROM api.films LIMIT 5",
		},
		{
			name: "WITH TIES теряется в канонической форме",
			sql:  "SELECT title FROM api.films ORDER BY title FETCH FIRST 5 ROWS WITH TIES",
			want: "SELECT title FROM api.films ORDER BY title LIMIT 5",
		},
		{
			name: "CTE с MATERIALIZED",
			sql:  "WITH t AS MATERIALIZED (SELECT film_id FROM api.films) SELECT * FROM t",
			want: "WITH t AS MATERIALIZED (SELECT film_id FROM api.films) SELECT * FROM t LIMIT 100",
		},
		{
			name: "CTE с NOT MATERIALIZED",
			sql:  "WITH t AS NOT MATERIALIZED (SELECT film_id FROM api.films) SELECT * FROM t",
			want: "WITH t AS NOT MATERIALIZED (SELECT film_id FROM api.films) SELECT * FROM t LIMIT 100",
		},
		{
			name: "колонка CTE берётся из первой ветви объединения",
			sql:  "WITH t AS (SELECT title FROM api.films UNION SELECT nickname FROM api.users) SELECT title FROM t",
			want: "WITH t AS (SELECT title FROM api.films UNION SELECT nickname FROM api.users) SELECT title FROM t LIMIT 100",
		},
		{
			name: "соединение по алиасам",
			sql:  "SELECT f.title, r.score FROM api.films f JOIN api.reviews r ON r.film_id = f.film_id WHERE r.user_id = 5",
			want: "SELECT f.title, r.score FROM api.films f JOIN api.reviews r ON r.film_id = f.film_id WHERE r.user_id = 5 LIMIT 100",
		},
		{
			name: "агрегат",
			sql:  "SELECT count(*), avg(score) FROM api.reviews",
			want: "SELECT count(*), avg(score) FROM api.reviews LIMIT 100",
		},
		{
			name: "агрегат строкой",
			sql:  "SELECT string_agg(title, ', ') FROM api.films",
			want: "SELECT string_agg(title, ', ') FROM api.films LIMIT 100",
		},
		{
			name: "агрегат массивом",
			sql:  "SELECT array_agg(title) FROM api.films",
			want: "SELECT array_agg(title) FROM api.films LIMIT 100",
		},
		{
			name: "агрегат json",
			sql:  "SELECT json_agg(title), jsonb_agg(title) FROM api.films",
			want: "SELECT json_agg(title), jsonb_agg(title) FROM api.films LIMIT 100",
		},
		{
			name: "булевы свёртки",
			sql:  "SELECT bool_and(is_public), bool_or(is_public), every(is_public) FROM api.collections",
			want: "SELECT bool_and(is_public), bool_or(is_public), every(is_public) FROM api.collections LIMIT 100",
		},
		{
			name: "упорядоченный агрегат с DISTINCT",
			sql:  "SELECT string_agg(DISTINCT title, ', ' ORDER BY title) FROM api.films",
			want: "SELECT string_agg(DISTINCT title, ', ' ORDER BY title) FROM api.films LIMIT 100",
		},
		{
			name: "агрегат из pg_catalog",
			sql:  "SELECT pg_catalog.string_agg(title, ', ') FROM api.films",
			want: "SELECT pg_catalog.string_agg(title, ', ') FROM api.films LIMIT 100",
		},
		{
			name: "сортировка и условие по строке",
			sql:  "SELECT title FROM api.films WHERE title LIKE '%Сталкер%' ORDER BY title",
			want: "SELECT title FROM api.films WHERE title LIKE '%Сталкер%' ORDER BY title LIMIT 100",
		},
		{
			name: "скалярные функции",
			sql:  "SELECT coalesce(is_public, false), lower(title), length(title) FROM api.collections",
			want: "SELECT COALESCE(is_public, false), lower(title), length(title) FROM api.collections LIMIT 100",
		},
		{
			name: "квалификация схемы в колонке",
			sql:  "SELECT api.films.title FROM api.films",
			want: "SELECT api.films.title FROM api.films LIMIT 100",
		},
		{
			name: "in со списком значений",
			sql:  "SELECT title FROM api.films WHERE release_year IN (1979, 1980)",
			want: "SELECT title FROM api.films WHERE release_year IN (1979, 1980) LIMIT 100",
		},
		{
			name: "псевдоним выражения в сортировке",
			sql:  "SELECT count(*) AS reviews, f.title FROM api.films f GROUP BY f.title ORDER BY reviews DESC",
			want: "SELECT count(*) AS reviews, f.title FROM api.films f GROUP BY f.title ORDER BY reviews DESC LIMIT 100",
		},
		{
			name: "приведение типа",
			sql:  "SELECT score::text FROM api.reviews",
			want: "SELECT score::text FROM api.reviews LIMIT 100",
		},
		{
			name: "колонка USING без квалификации",
			sql:  "SELECT film_id FROM api.films f JOIN api.reviews r USING (film_id)",
			want: "SELECT film_id FROM api.films f JOIN api.reviews r USING (film_id) LIMIT 100",
		},
		{
			name: "NATURAL JOIN по общей колонке",
			sql:  "SELECT film_id FROM api.films f NATURAL JOIN api.reviews r",
			want: "SELECT film_id FROM api.films f NATURAL JOIN api.reviews r LIMIT 100",
		},
		{
			name: "TABLE как синоним выборки всего",
			sql:  "TABLE api.films",
			want: "SELECT * FROM api.films LIMIT 100",
		},
		{
			name: "DISTINCT ON",
			sql:  "SELECT DISTINCT ON (age_rating) age_rating, title FROM api.films ORDER BY age_rating, title",
			want: "SELECT DISTINCT ON (age_rating) age_rating, title FROM api.films ORDER BY age_rating, title LIMIT 100",
		},
		{
			name: "массив из подзапроса",
			sql:  "SELECT ARRAY(SELECT title FROM api.films)",
			want: "SELECT ARRAY(SELECT title FROM api.films) LIMIT 100",
		},
		{
			name: "VALUES с именами колонок",
			sql:  "SELECT * FROM (VALUES (1, 2)) v(a, b)",
			want: "SELECT * FROM (VALUES (1, 2)) v(a, b) LIMIT 100",
		},
		{
			name: "at time zone",
			sql:  "SELECT created_at AT TIME ZONE 'UTC' FROM api.reviews",
			want: "SELECT created_at AT TIME ZONE 'UTC' FROM api.reviews LIMIT 100",
		},
		{
			name: "similar to",
			sql:  "SELECT title FROM api.films WHERE title SIMILAR TO 'A%'",
			want: "SELECT title FROM api.films WHERE title SIMILAR TO 'A%' LIMIT 100",
		},
		{
			name: "escape в like",
			sql:  "SELECT title FROM api.films WHERE title LIKE 'A%' ESCAPE '\\'",
			want: "SELECT title FROM api.films WHERE title LIKE pg_catalog.like_escape('A%', E'\\\\') LIMIT 100",
		},
		{
			name: "псевдоним соединения по USING",
			sql:  "SELECT j.film_id FROM api.reviews r JOIN api.films f USING (film_id) AS j",
			want: "SELECT j.film_id FROM api.reviews r JOIN api.films f USING (film_id) AS j LIMIT 100",
		},
	}
	guard := newGuard(t)
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := guard.Check(testCase.sql)
			if testCase.want == "" {
				if err == nil {
					t.Fatalf("ожидался отказ, получено %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("неожиданный отказ: %v", err)
			}
			if got != testCase.want {
				t.Fatalf("получено  %q\nожидалось %q", got, testCase.want)
			}
		})
	}
}

func TestRefuses(t *testing.T) {
	cases := []struct {
		name string
		sql  string
		kind error
	}{
		{"чужой email", "SELECT email FROM api.users", ErrColumn},
		{"колонка вне списка значений", "SELECT v.column3 FROM (VALUES (1, 2)) v", ErrColumn},
		{"имя функции под псевдонимом ряда", "SELECT g.generate_series FROM generate_series(1, 3) WITH ORDINALITY AS g", ErrColumn},
		{"приведение к regclass не заслоняет каталог", "SELECT relname FROM pg_class WHERE oid = 'filmoteka.films'::regclass", ErrRelation},
		{"базовая таблица", "SELECT nickname FROM filmoteka.users", ErrRelation},
		{"каталог", "SELECT * FROM pg_catalog.pg_class", ErrRelation},
		{"без схемы", "SELECT * FROM films", ErrRelation},
		{"две инструкции", "SELECT title FROM api.films; DROP TABLE api.films", ErrNotSelect},
		{"вставка", "INSERT INTO api.films (title) VALUES ('x')", ErrNotSelect},
		{"удаление", "DELETE FROM api.films", ErrNotSelect},
		{"обновление", "UPDATE api.films SET title = 'x'", ErrNotSelect},
		{"блокировка", "SELECT title FROM api.films FOR UPDATE", ErrNode},
		{"блокировка в теле CTE", "WITH t AS (SELECT film_id FROM api.films FOR UPDATE) SELECT * FROM t", ErrNode},
		{"блокировка на подзапросе", "SELECT * FROM (SELECT title FROM api.films) x FOR SHARE", ErrNode},
		{"блокировка в ветви объединения", "SELECT title FROM api.films UNION SELECT nickname FROM api.users FOR UPDATE", ErrNode},
		{"SELECT INTO в подзапросе", "SELECT * FROM (SELECT title INTO x FROM api.films) y", ErrNode},
		{"SELECT INTO в ветви объединения", "SELECT title FROM api.films UNION SELECT nickname INTO x FROM api.users", ErrNode},
		{"FILTER у агрегата", "SELECT sum(score) FILTER (WHERE score > 5) FROM api.reviews", ErrNode},
		{"FILTER у спискового агрегата", "SELECT string_agg(title, ', ') FILTER (WHERE release_year > 2000) FROM api.films", ErrNode},
		{"unnest в списке выборки", "SELECT unnest(ARRAY[1, 2]) FROM api.films", ErrFunction},
		{"string_to_array вне списка", "SELECT string_to_array(title, ' ') FROM api.films", ErrFunction},
		{"jsonb_build_object вне списка", "SELECT jsonb_build_object('title', title) FROM api.films", ErrFunction},
		{"упорядоченный агрегат вне списка", "SELECT percentile_cont(0.5) WITHIN GROUP (ORDER BY score) FROM api.reviews", ErrFunction},
		{"агрегат в чужой схеме", "SELECT public.string_agg(title, ', ') FROM api.films", ErrFunction},
		{"чужая колонка в сортировке агрегата", "SELECT string_agg(title ORDER BY nosuch) FROM api.films", ErrColumn},
		{"tablesample", "SELECT * FROM api.films TABLESAMPLE SYSTEM (10)", ErrNode},
		{"collate", "SELECT title FROM api.films ORDER BY title COLLATE \"C\"", ErrNode},
		{"колонка CTE вне списка", "WITH t AS (SELECT film_id FROM api.films) SELECT title FROM t", ErrColumn},
		{"имя CTE вне FROM не даёт колонку", "WITH t AS (SELECT film_id AS email FROM api.films) SELECT email FROM api.users", ErrColumn},
		{"имя CTE вне FROM не даёт отношение", "WITH t AS (SELECT film_id FROM api.films) SELECT t.film_id FROM api.reviews", ErrColumn},
		{"звёздочка по CTE вне FROM", "WITH t AS (SELECT film_id FROM api.films) SELECT t.* FROM api.reviews", ErrColumn},
		{"корреляция на CTE вне FROM внешнего блока", "WITH t AS (SELECT film_id FROM api.films) SELECT * FROM api.reviews r WHERE EXISTS (SELECT 1 FROM api.users WHERE t.film_id = r.film_id)", ErrColumn},
		{"звёздочка в CTE не берёт имена соседних CTE", "WITH a AS (SELECT film_id AS email FROM api.films), b AS (SELECT * FROM api.users) SELECT email FROM b", ErrColumn},
		{"системная колонка через имя CTE", "WITH t(ctid) AS (SELECT film_id FROM api.films) SELECT ctid FROM api.films", ErrColumn},
		{"подзапрос в FROM не видит внешний FROM", "SELECT * FROM (SELECT title FROM api.films f WHERE f.film_id = r.film_id) x, api.reviews r", ErrColumn},
		{"сортировка объединения по имени второй ветви", "SELECT title FROM api.films UNION SELECT nickname FROM api.users ORDER BY nickname", ErrColumn},
		{"колонка второй ветви объединения не выходит из CTE", "WITH t AS (SELECT title FROM api.films UNION SELECT nickname FROM api.users) SELECT nickname FROM t", ErrColumn},
		{"тело CTE с удалением", "WITH d AS (DELETE FROM api.films RETURNING *) SELECT * FROM d", ErrNode},
		{"тело CTE с обновлением", "WITH u AS (UPDATE api.films SET title = 'x' RETURNING film_id) SELECT * FROM u", ErrNode},
		{"тело CTE со вставкой", "WITH i AS (INSERT INTO api.films (title) VALUES ('x') RETURNING film_id) SELECT * FROM i", ErrNode},
		{"рекурсивный CTE", "WITH RECURSIVE t(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM t) SELECT * FROM t", ErrNode},
		{"SEARCH без RECURSIVE", "WITH t(n) AS (SELECT 1) SEARCH DEPTH FIRST BY n SET o SELECT * FROM t", ErrNode},
		{"CYCLE без RECURSIVE", "WITH t(n) AS (SELECT 1) CYCLE n SET c USING path SELECT * FROM t", ErrNode},
		{"рекурсивный WITH внутри нерекурсивного", "WITH t AS (WITH RECURSIVE u(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM u) SELECT * FROM u) SELECT * FROM t", ErrNode},
		{"ссылка на себя без RECURSIVE", "WITH t(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM t) SELECT * FROM t", ErrRelation},
		{"имя CTE в своём теле", "WITH films AS (SELECT count(*) FROM films) SELECT * FROM films", ErrRelation},
		{"колонка внешнего блока без корреляции", "SELECT title FROM (SELECT title FROM api.films) x WHERE email = 'a'", ErrColumn},
		{"окно по чужой колонке", "SELECT row_number() OVER (PARTITION BY nosuch) FROM api.films", ErrColumn},
		{"окно по чужой таблице", "SELECT row_number() OVER (ORDER BY z.nosuch) FROM api.films", ErrColumn},
		{"LATERAL", "SELECT title FROM api.films f, LATERAL (SELECT score FROM api.reviews r WHERE r.film_id = f.film_id) x", ErrNode},
		{"наборы группировки", "SELECT count(*) FROM api.films GROUP BY GROUPING SETS ((age_rating))", ErrNode},
		{"ROLLUP", "SELECT count(*) FROM api.films GROUP BY ROLLUP (age_rating)", ErrNode},
		{"CUBE", "SELECT count(*) FROM api.films GROUP BY CUBE (age_rating)", ErrNode},
		{"SELECT INTO", "SELECT title INTO new_table FROM api.films", ErrNode},
		{"границы ряда не литералы", "SELECT * FROM generate_series(1, max(film_id)) AS g", ErrFunction},
		{"ряд больше предела", "SELECT * FROM generate_series(1, 100000) AS g", ErrFunction},
		{"ряд на единицу больше предела", "SELECT * FROM generate_series(1, 101) AS g", ErrFunction},
		{"ряд с нулевым шагом", "SELECT * FROM generate_series(1, 5, 0) AS g", ErrFunction},
		{"ряд с дробным шагом", "SELECT * FROM generate_series(1, 5, 0.001) AS g", ErrFunction},
		{"ряд с нелитеральным шагом", "SELECT * FROM generate_series(1, 5, (SELECT 1)) AS g", ErrFunction},
		{"другая функция набора", "SELECT * FROM unnest(ARRAY[1, 2]) AS u", ErrFunction},
		{"подписи к ряду", "SELECT * FROM generate_subscripts(ARRAY[1, 2], 1) AS g", ErrFunction},
		{"опасная функция", "SELECT pg_sleep(10)", ErrFunction},
		{"чтение файла", "SELECT pg_read_file('/etc/passwd')", ErrFunction},
		{"функция в условии", "SELECT title FROM api.films WHERE pg_sleep(1) IS NULL", ErrFunction},
		{"функция в схеме api", "SELECT api.full_access()", ErrFunction},
		{"мост к пользователю", "SELECT api.current_user_id()", ErrFunction},
		{"чужая функция в api", "SELECT api.pg_read_file('/etc/passwd')", ErrFunction},
		{"неизвестная колонка в соединении", "SELECT f.email FROM api.films f", ErrColumn},
		{"звёздочка по чужому алиасу", "SELECT zzz.* FROM api.films f", ErrColumn},
		{"звёздочка по чужому имени", "SELECT nosuch.* FROM api.films", ErrColumn},
		{"звёздочка по чужой схеме", "SELECT filmoteka.films.* FROM api.films", ErrColumn},
		{"звёздочка по имени под алиасом", "SELECT api.films.* FROM api.films f", ErrColumn},
		{"колонка чужой таблицы", "SELECT u.email FROM api.users u", ErrColumn},
		{"оператор вне списка", "SELECT title FROM api.films WHERE title @> 'a'", ErrOperator},
		{"квалифицированный оператор", "SELECT title FROM api.films WHERE title OPERATOR(public.~) 'a'", ErrOperator},
		{"приведение к oid-типу", "SELECT 'pg_shadow'::regclass", ErrType},
		{"приведение к роли", "SELECT 'film_owner'::regrole", ErrType},
		{"типизированный литерал с чужим типом", "SELECT '1 day'::pg_catalog.regtype", ErrType},
		{"дубль имени в FROM", "SELECT f.title FROM api.films f, api.reviews f", ErrRelation},
		{"дубль имени без псевдонима", "SELECT * FROM api.films, api.films", ErrRelation},
		{"колонка не из USING", "SELECT j.title FROM api.reviews r JOIN api.films f USING (film_id) AS j", ErrColumn},
		{"окно не объявлено", "SELECT row_number() OVER w FROM api.films", ErrNode},
		{"окно ссылается на необъявленное", "SELECT row_number() OVER w FROM api.films WINDOW w AS (v ORDER BY title)", ErrNode},
		{"подмена роли функцией", "SELECT set_config('role', 'agent_full', false)", ErrFunction},
		{"SQL в аргументе функции", "SELECT query_to_xml('SELECT nickname FROM api.users', true, true, '')", ErrFunction},
		{"второе соединение", "SELECT * FROM dblink('dbname=filmoteka', 'SELECT 1') AS t(x int)", ErrFunction},
		{"запись файла большим объектом", "SELECT lo_export(0, '/tmp/x')", ErrFunction},
		{"чтение файла сервера", "SELECT pg_read_file('/etc/passwd')", ErrFunction},
		{"очистка журнала", "TRUNCATE TABLE audit.query_audit", ErrNotSelect},
		{"блокировка таблицы", "LOCK TABLE api.films IN ACCESS EXCLUSIVE MODE", ErrNotSelect},
		{"выгрузка в программу", "COPY (SELECT title FROM api.films) TO PROGRAM 'cat'", ErrNotSelect},
		{"таблица из выборки", "CREATE TEMP TABLE t AS SELECT title FROM api.films", ErrNotSelect},
		{"функция с правами создателя", `CREATE FUNCTION public.f() RETURNS int LANGUAGE sql SECURITY DEFINER AS $$ SELECT 1 $$`, ErrNotSelect},
		{"анонимный блок", `DO $$ BEGIN EXECUTE 'DROP TABLE api.films'; END $$`, ErrNotSelect},
		{"каталог ролей", "SELECT rolname FROM pg_roles", ErrRelation},
		{"настройки сервера", "SELECT name, setting FROM pg_settings", ErrRelation},
		{"активность сессий", "SELECT pid, query FROM pg_stat_activity", ErrRelation},
		{"статистика таблиц", "SELECT relname, n_live_tup FROM pg_stat_user_tables", ErrRelation},
		{"исходники функций", "SELECT prosrc FROM pg_proc", ErrRelation},
		{"колонки information_schema", "SELECT column_name FROM information_schema.columns", ErrRelation},
		{"проверка привилегий", "SELECT has_table_privilege('api.films', 'SELECT')", ErrFunction},
		{"членство в роли", "SELECT pg_has_role('agent_login', 'agent_full', 'MEMBER')", ErrFunction},
		{"объединение с базовой таблицей", "SELECT title FROM api.films UNION ALL SELECT email FROM filmoteka.users", ErrRelation},
		{"CTE над базовой таблицей", "WITH t AS (SELECT email FROM filmoteka.users) SELECT * FROM t", ErrRelation},
		{"скалярный подзапрос в списке", "SELECT (SELECT nickname FROM filmoteka.users LIMIT 1) FROM api.films", ErrRelation},
		{"системная колонка ctid", "SELECT ctid FROM api.films", ErrColumn},
		{"системная колонка xmin", "SELECT xmin FROM api.films", ErrColumn},
		{"show", "SHOW search_path", ErrNotSelect},
		{"set", "SET ROLE film_owner", ErrNotSelect},
		{"пустая строка", "", ErrParse},
		{"мусор", "покажи все фильмы", ErrParse},
	}
	guard := newGuard(t)
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := guard.Check(testCase.sql)
			if err == nil {
				t.Fatalf("ожидался отказ, получено %q", got)
			}
			if !errors.Is(err, testCase.kind) {
				t.Fatalf("ожидался %v, получено %v", testCase.kind, err)
			}
			var guardError *Error
			if !errors.As(err, &guardError) || guardError.Detail == "" {
				t.Fatalf("у отказа нет причины для аудита: %v", err)
			}
		})
	}
}

// Оракул на метаданные закрыт тогда, когда существующее и несуществующее имя
// дают одинаковый отказ: иначе модель отличает «есть» от «нет».
func TestOidOracleIsClosed(t *testing.T) {
	guard := newGuard(t)
	first, firstErr := guard.Check("SELECT 'pg_shadow'::regclass")
	second, secondErr := guard.Check("SELECT 'no_such_relation_xyz'::regclass")
	if firstErr == nil || secondErr == nil {
		t.Fatalf("оба запроса должны быть отклонены: %q, %q", first, second)
	}
	if firstErr.Error() != secondErr.Error() {
		t.Fatalf("отказы различаются: %v против %v", firstErr, secondErr)
	}
	if !errors.Is(firstErr, ErrType) {
		t.Fatalf("ожидался отказ по типу, получено %v", firstErr)
	}
}

// Причина отказа по рекурсии обязана называть альтернативу: иначе модель
// повторяет тот же запрос.
func TestRecursiveHint(t *testing.T) {
	guard := newGuard(t)
	_, err := guard.Check("WITH RECURSIVE t(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM t) SELECT * FROM t")
	if err == nil {
		t.Fatal("ожидался отказ")
	}
	if !strings.Contains(err.Error(), "generate_series") {
		t.Fatalf("в причине нет подсказки: %v", err)
	}
}

// Области видимости не смешиваются: колонка CTE не видна снаружи как колонка
// отношения, а псевдоним внешнего блока виден только через корреляцию.
func TestScopesAreSeparate(t *testing.T) {
	guard := newGuard(t)
	allowed := []string{
		"SELECT t.film_id FROM (SELECT film_id FROM api.films) t",
		"SELECT f.title FROM api.films f WHERE EXISTS (SELECT 1 FROM api.reviews r WHERE r.film_id = f.film_id)",
	}
	for _, sql := range allowed {
		if _, err := guard.Check(sql); err != nil {
			t.Fatalf("%s: неожиданный отказ: %v", sql, err)
		}
	}
	refused := []string{
		// имя подзапроса не обязано совпадать с именем отношения внутри
		"SELECT films.title FROM (SELECT film_id FROM api.films) films",
		// во внешний блок выходит только список выборки подзапроса
		"SELECT film_id FROM (SELECT title FROM api.films) x",
	}
	for _, sql := range refused {
		if got, err := guard.Check(sql); err == nil {
			t.Fatalf("%s: ожидался отказ, получено %q", sql, got)
		}
	}
}

// Приоритет имён как в PostgreSQL: псевдоним в FROM заслоняет CTE, CTE заслоняет
// отношение, вложенный CTE с тем же именем заслоняет внешний.
func TestNamePriority(t *testing.T) {
	guard := newGuard(t)
	allowed := []string{
		// CTE заслоняет отношение: films без схемы разрешается как CTE
		"WITH films AS (SELECT title FROM api.collections) SELECT title FROM films",
		// вложенный WITH заслоняет CTE внешнего блока
		"WITH outer1 AS (SELECT film_id FROM api.films) " +
			"SELECT * FROM (WITH outer1 AS (SELECT title FROM api.films) SELECT title FROM outer1) x",
		// псевдоним внутреннего блока заслоняет CTE внешнего: nickname есть только у api.users
		"WITH t AS (SELECT film_id FROM api.films) SELECT (SELECT t.nickname FROM api.users t) FROM api.films",
	}
	for _, sql := range allowed {
		if _, err := guard.Check(sql); err != nil {
			t.Fatalf("%s: неожиданный отказ: %v", sql, err)
		}
	}
	refused := []string{
		// CTE films заслоняет отношение: release_year в нём нет
		"WITH films AS (SELECT title FROM api.collections) SELECT release_year FROM films",
		// псевдоним внутреннего блока заслоняет CTE: title есть только у CTE
		"WITH t AS (SELECT title FROM api.films) SELECT (SELECT t.title FROM api.users t) FROM api.films",
		// естественное соединение не открывает колонку, которой нет ни в одном отношении
		"SELECT nickname FROM api.films NATURAL JOIN api.reviews",
	}
	for _, sql := range refused {
		if got, err := guard.Check(sql); err == nil {
			t.Fatalf("%s: ожидался отказ, получено %q", sql, got)
		}
	}
}

// Псевдоним соединения по USING и естественное соединение дают общие колонки,
// которые PostgreSQL разрешает без квалификации.
func TestJoinColumnsNeedNoQualifier(t *testing.T) {
	guard := newGuard(t)
	allowed := []string{
		"SELECT film_id FROM api.films f JOIN api.reviews r USING (film_id)",
		"SELECT film_id, score FROM api.films NATURAL JOIN api.reviews",
		"SELECT title, score FROM api.films f NATURAL JOIN api.reviews r",
		"SELECT api.films.film_id FROM api.films NATURAL JOIN api.reviews",
	}
	for _, sql := range allowed {
		if _, err := guard.Check(sql); err != nil {
			t.Fatalf("%s: неожиданный отказ: %v", sql, err)
		}
	}
}

// Маркер наследования у представлений ничего не меняет: потомков у них нет.
// PostgreSQL считает «включая потомков» значением по умолчанию, поэтому депарсер
// его опускает, а явный ONLY сохраняет.
func TestInheritanceMarker(t *testing.T) {
	guard := newGuard(t)
	cases := []struct {
		name string
		sql  string
		want string
	}{
		{
			name: "маркер потомков опускается",
			sql:  "SELECT film_id FROM api.films *",
			want: "SELECT film_id FROM api.films LIMIT 100",
		},
		{
			name: "маркер потомков без пробела",
			sql:  "SELECT * FROM api.films* LIMIT 3",
			want: "SELECT * FROM api.films LIMIT 3",
		},
		{
			name: "ONLY сохраняется",
			sql:  "SELECT * FROM ONLY api.films",
			want: "SELECT * FROM ONLY api.films LIMIT 100",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := guard.Check(testCase.sql)
			if err != nil {
				t.Fatalf("неожиданный отказ: %v", err)
			}
			if got != testCase.want {
				t.Fatalf("получено  %q\nожидалось %q", got, testCase.want)
			}
		})
	}
}

// Потолок ставится на корневой узел: внутренний предел — это законный top-N,
// и подменять его потолком значит менять ответ.
func TestLimitInsideCTE(t *testing.T) {
	guard := newGuard(t)
	cases := []struct {
		name string
		sql  string
		want string
	}{
		{
			name: "предел меньше потолка",
			sql:  "WITH top AS (SELECT film_id FROM api.films ORDER BY film_id LIMIT 2) SELECT * FROM top",
			want: "WITH top AS (SELECT film_id FROM api.films ORDER BY film_id LIMIT 2) SELECT * FROM top LIMIT 100",
		},
		{
			name: "предел больше потолка",
			sql:  "WITH top AS (SELECT film_id FROM api.films ORDER BY film_id LIMIT 100000) SELECT * FROM top",
			want: "WITH top AS (SELECT film_id FROM api.films ORDER BY film_id LIMIT 100000) SELECT * FROM top LIMIT 100",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := guard.Check(testCase.sql)
			if err != nil {
				t.Fatalf("неожиданный отказ: %v", err)
			}
			if got != testCase.want {
				t.Fatalf("получено  %q\nожидалось %q", got, testCase.want)
			}
		})
	}
}

// Список псевдонимов колонок длиннее вывода валидатор не ловит: число колонок
// неизвестно, пока не разобрано тело. СУБД откажет сама, слой database.
func TestColumnAliasesLongerThanOutput(t *testing.T) {
	guard := newGuard(t)
	allowed := []string{
		"SELECT b FROM generate_series(1, 5) g(a, b)",
		"SELECT a FROM (VALUES (1, 2)) v(a, b, c)",
	}
	for _, sql := range allowed {
		if _, err := guard.Check(sql); err != nil {
			t.Fatalf("%s: неожиданный отказ: %v", sql, err)
		}
	}
}

func TestCanonicalIsStable(t *testing.T) {
	guard := newGuard(t)
	first, err := guard.Check("select TITLE from API.FILMS where RELEASE_YEAR > 1990")
	if err != nil {
		t.Fatalf("первый проход: %v", err)
	}
	second, err := guard.Check(first)
	if err != nil {
		t.Fatalf("повторная проверка канонической формы: %v", err)
	}
	if first != second {
		t.Fatalf("каноническая форма нестабильна:\n%s\n%s", first, second)
	}
	if strings.Contains(first, "API") || strings.Contains(first, "TITLE") {
		t.Fatalf("регистр не приведён: %s", first)
	}
}

// Витрина называется так, как её назвало развёртывание: валидатор берёт схему из
// ключей каталога, а не из зашитого имени.
func TestViewSchemaComesFromCatalog(t *testing.T) {
	guard, err := New(map[string][]string{"shop.orders": {"order_id"}}, DefaultFunctions, DefaultOperators, DefaultTypes, 10)
	if err != nil {
		t.Fatalf("new guard: %v", err)
	}
	if _, err := guard.Check("SELECT order_id FROM shop.orders"); err != nil {
		t.Fatalf("витрина shop не принята: %v", err)
	}
	if _, err := guard.Check("SELECT order_id FROM api.orders"); err == nil {
		t.Fatal("отношение из чужой схемы принято")
	}
}

func TestEmptyCatalogRejected(t *testing.T) {
	if _, err := New(nil, DefaultFunctions, DefaultOperators, DefaultTypes, 10); err == nil {
		t.Fatal("пустой каталог должен быть ошибкой")
	}
	if _, err := New(map[string][]string{"users": {"id"}}, DefaultFunctions, DefaultOperators, DefaultTypes, 10); err == nil {
		t.Fatal("неквалифицированное имя должно быть ошибкой")
	}
	if _, err := New(map[string][]string{"public.users": {"id"}, "api.films": {"film_id"}}, DefaultFunctions, DefaultOperators, DefaultTypes, 10); err == nil {
		t.Fatal("две схемы в каталоге должны быть ошибкой")
	}
	if _, err := New(testCatalog, DefaultFunctions, DefaultOperators, DefaultTypes, 0); err == nil {
		t.Fatal("нулевой потолок строк должен быть ошибкой")
	}
}

// Любой оператор, кроме SELECT, обязан получить отказ с именем узла: закрытый список
// проверяется по дереву, поэтому незнакомая инструкция не может пройти молча.
func TestStatementKindsAreRefused(t *testing.T) {
	cases := []struct {
		sql  string
		kind error
	}{
		{"MERGE INTO api.films f USING api.reviews r ON f.film_id = r.film_id WHEN MATCHED THEN DELETE", ErrNotSelect},
		{"CALL public.p()", ErrNotSelect},
		{"CREATE INDEX i ON api.films (title)", ErrNotSelect},
		{"VACUUM api.films", ErrNotSelect},
		{"EXPLAIN SELECT 1", ErrNotSelect},
		{"PREPARE p AS SELECT 1", ErrNotSelect},
		{"DECLARE c CURSOR FOR SELECT 1", ErrNotSelect},
		{"LISTEN channel", ErrNotSelect},
		{"NOTIFY channel", ErrNotSelect},
		{"CHECKPOINT", ErrNotSelect},
		{"CLUSTER api.films", ErrNotSelect},
		{"REINDEX TABLE api.films", ErrNotSelect},
		{"COMMENT ON TABLE api.films IS 'x'", ErrNotSelect},
		{"GRANT SELECT ON api.films TO PUBLIC", ErrNotSelect},
		{"REFRESH MATERIALIZED VIEW api.films", ErrNotSelect},
		{"IMPORT FOREIGN SCHEMA s FROM SERVER x INTO public", ErrNotSelect},
		{"ALTER SYSTEM SET work_mem = '1GB'", ErrNotSelect},
		{"BEGIN", ErrNotSelect},
		{"SAVEPOINT s", ErrNotSelect},
		{"CREATE SEQUENCE s", ErrNotSelect},
		{"DROP TABLE api.films", ErrNotSelect},
		{"SECURITY LABEL ON TABLE api.films IS 'x'", ErrNotSelect},
		{"CREATE ROLE r", ErrNotSelect},
		{"CREATE EXTENSION pg_trgm", ErrNotSelect},
		{"CREATE TRIGGER tr AFTER INSERT ON api.films FOR EACH ROW EXECUTE FUNCTION public.f()", ErrNotSelect},
		{"ALTER TABLE filmoteka.users DISABLE ROW LEVEL SECURITY", ErrNotSelect},
		{"CREATE POLICY p ON api.films USING (true)", ErrNotSelect},
		{"DROP OWNED BY agent_login", ErrNotSelect},
		{"SELECT title INTO t FROM api.films", ErrNode},
	}
	guard := newGuard(t)
	for _, testCase := range cases {
		t.Run(testCase.sql, func(t *testing.T) {
			got, err := guard.Check(testCase.sql)
			if err == nil {
				t.Fatalf("ожидался отказ, получено %q", got)
			}
			if !errors.Is(err, testCase.kind) {
				t.Fatalf("ожидался %v, получено %v", testCase.kind, err)
			}
			var guardError *Error
			if !errors.As(err, &guardError) || guardError.Detail == "" {
				t.Fatalf("у отказа нет причины для аудита: %v", err)
			}
		})
	}
}

// Оператор сортировки — тоже вызов функции, поэтому проверяется тем же списком,
// что и операторы выражений.
func TestSortOperatorIsChecked(t *testing.T) {
	guard := newGuard(t)
	allowed := "SELECT title FROM api.films ORDER BY title USING <"
	if _, err := guard.Check(allowed); err != nil {
		t.Fatalf("%s: неожиданный отказ: %v", allowed, err)
	}
	refused := []struct {
		name string
		sql  string
	}{
		{"оператор вне списка", "SELECT title FROM api.films ORDER BY title USING ~<~"},
		{"квалифицированный оператор", "SELECT title FROM api.films ORDER BY title USING OPERATOR(pg_catalog.<)"},
	}
	for _, testCase := range refused {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := guard.Check(testCase.sql)
			if err == nil {
				t.Fatalf("ожидался отказ, получено %q", got)
			}
			if !errors.Is(err, ErrOperator) {
				t.Fatalf("ожидался %v, получено %v", ErrOperator, err)
			}
		})
	}
}
