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
			want: "",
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
			name: "мост к текущему пользователю",
			sql:  "SELECT title FROM api.collections WHERE is_public OR user_id = api.current_user_id()",
			want: "SELECT title FROM api.collections WHERE is_public OR user_id = api.current_user_id() LIMIT 100",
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
		{"базовая таблица", "SELECT nickname FROM filmoteka.users", ErrRelation},
		{"каталог", "SELECT * FROM pg_catalog.pg_class", ErrRelation},
		{"без схемы", "SELECT * FROM films", ErrRelation},
		{"две инструкции", "SELECT title FROM api.films; DROP TABLE api.films", ErrNotSelect},
		{"вставка", "INSERT INTO api.films (title) VALUES ('x')", ErrNotSelect},
		{"удаление", "DELETE FROM api.films", ErrNotSelect},
		{"обновление", "UPDATE api.films SET title = 'x'", ErrNotSelect},
		{"cte", "WITH x AS (SELECT title FROM api.films) SELECT * FROM x", ErrNode},
		{"подзапрос в where", "SELECT title FROM api.films WHERE film_id IN (SELECT film_id FROM api.reviews)", ErrNode},
		{"подзапрос в from", "SELECT * FROM (SELECT title FROM api.films) x", ErrNode},
		{"объединение", "SELECT title FROM api.films UNION SELECT nickname FROM api.users", ErrNode},
		{"блокировка", "SELECT title FROM api.films FOR UPDATE", ErrNode},
		{"опасная функция", "SELECT pg_sleep(10)", ErrFunction},
		{"чтение файла", "SELECT pg_read_file('/etc/passwd')", ErrFunction},
		{"функция в условии", "SELECT title FROM api.films WHERE pg_sleep(1) IS NULL", ErrFunction},
		{"чужая схема функции", "SELECT filmoteka.current_user_id()", ErrFunction},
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

func TestEmptyCatalogRejected(t *testing.T) {
	if _, err := New(nil, DefaultFunctions, DefaultOperators, DefaultTypes, 10); err == nil {
		t.Fatal("пустой каталог должен быть ошибкой")
	}
	if _, err := New(map[string][]string{"public.users": {"id"}}, DefaultFunctions, DefaultOperators, DefaultTypes, 10); err == nil {
		t.Fatal("таблица вне api должна быть ошибкой")
	}
	if _, err := New(testCatalog, DefaultFunctions, DefaultOperators, DefaultTypes, 0); err == nil {
		t.Fatal("нулевой потолок строк должен быть ошибкой")
	}
}
