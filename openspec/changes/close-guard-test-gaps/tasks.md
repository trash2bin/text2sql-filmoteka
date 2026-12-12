## 1. Приоритет имён в соединениях

- [x] 1.1 Тесты в `internal/sqlguard/guard_test.go`: `JOIN api.films f USING (film_id) AS j`
      — `j.film_id` разрешён, `j.title` отклонён; `SELECT film_id FROM api.films f JOIN
      api.reviews r USING (film_id)` — колонка без отношения разрешена.
      Проверка: `go test ./internal/sqlguard -run TestNamePriority -v`.
- [x] 1.2 Тесты `NATURAL JOIN`: общая колонка разрешена без отношения, колонка одного
      отношения без квалификации отклонена с именем колонки.
      Проверка: `go test ./internal/sqlguard -run TestNamePriority -v`.
- [x] 1.3 Если 1.1 или 1.2 падают — починить разрешение имён в `scope.go`/`blocks.go` по
      требованию «Приоритет имён как в PostgreSQL», не ослабляя проверку схемы.
      Проверка: тесты 1.1–1.2 зелёные, весь `go test ./internal/sqlguard` зелёный.

## 2. Предел внутри тела CTE

- [x] 2.1 Тест: `WITH top AS (SELECT film_id FROM api.films ORDER BY film_id LIMIT 2)
      SELECT * FROM top` — `LIMIT 2` остаётся в теле, потолок приложения появляется на
      корне. Проверка: `go test ./internal/sqlguard -run TestLimit -v`.
- [x] 2.2 Тест, что число строк ограничивает корневой потолок, а не внутренний предел:
      каноническая форма содержит два `LIMIT` с разными значениями.
      Проверка: тот же прогон, разбор канонической формы.

## 3. Маркер наследования и длина списка псевдонимов

- [x] 3.1 Тест `api.films *`: запрос разрешён, в канонической форме маркера нет —
      форма совпадает с формой без маркера (`inh = true` — значение по умолчанию).
      Проверка: `go test ./internal/sqlguard -run TestInheritance -v`.
- [x] 3.2 Тест `ONLY api.films`: запрос разрешён, маркер в канонической форме остаётся;
      случай «маркер ONLY сохраняется» переезжает из `TestAllows` в тот же тест.
      Проверка: тот же прогон.
- [x] 3.3 Тест `SELECT b FROM generate_series(1, 5) g(a, b)`: запрос проходит валидатор
      (известное расхождение §6#12) — тест падает, если поведение изменится молча.
      Проверка: `go test ./internal/sqlguard -run TestColumnAliases -v`.

## 4. Пределы сессии на стенде

- [x] 4.1 Тест в `internal/exec/stand_test.go`: через раннер исполнить
      `SELECT current_setting('statement_timeout'), current_setting('lock_timeout'),
      current_setting('work_mem'), current_setting('search_path')` и сверить
      нормализованные значения с `exec.Options`. Проверка:
      `go test ./internal/exec -run TestLimitsReachTheSession -v`.
- [x] 4.2 Тест, что `current_setting('temp_file_limit')` не равен `-1`, то есть предел
      выставлен на уровне базы. Проверка: тот же прогон.

## 5. Оператор сортировки

- [x] 5.1 Тест `TestSortOperatorIsChecked`: `ORDER BY title USING <` проходит,
      `USING ~<~` и `USING OPERATOR(pg_catalog.<)` отклоняются с `ErrOperator`.
      Проверка: `go test ./internal/sqlguard -run TestSortOperatorIsChecked -v`.
- [x] 5.2 Проверка `SortBy.useOp` в обходе блока через общую функцию имени оператора:
      список операторов остаётся один. Проверка: тот же прогон.

## 6. Документация

- [x] 6.1 `docs/research/sql-surface.md` §7: убрать строки, закрытые тестами, оставшиеся
      превратить в ссылку на решение и на тест; §6#9 и §6#12 получают имена тестов.
      Проверка: в §7 нет строки без теста или без ссылки на решение.
- [x] 6.2 Переснять матрицу приложения A, если правка из 1.3 изменила поведение;
      расхождений с документом ноль. Проверка: прогон 120 запросов, сравнение с таблицей.
- [x] 6.3 Записать решения этого change'а в `docs/decisions.md` следующими номерами:
      предел внутри CTE, маркер наследования, длина списка псевдонимов, пределы сессии
      проверяются чтением настроек, оператор сортировки идёт по общему списку.
      Проверка: каждый пункт §7 ссылается на номер.

## 7. Гейт

- [x] 7.1 `./scripts/check.sh` зелёный: 35 сценариев стенда, `-race`, `vet`, `gofmt`,
      `openspec validate --all --strict`. Проверка: вывод гейта без ошибок.
