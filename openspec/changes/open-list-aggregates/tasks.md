# Tasks

## 1. Валидатор

- [x] 1.1 Добавить `string_agg`, `array_agg`, `json_agg`, `jsonb_agg`, `bool_and`, `bool_or` и `every` в `DefaultFunctions`; проверить `go test ./internal/sqlguard`
- [x] 1.2 Добавить в `TestAllows` случаи на каждый новый агрегат, на `string_agg(DISTINCT ... ORDER BY ...)`, на `every` и на `pg_catalog.string_agg`; проверить `go test ./internal/sqlguard -run TestAllows`
- [x] 1.3 Добавить в `TestRefuses` случаи на сохранение отказов: `FILTER`, `unnest`, `string_to_array`, `jsonb_build_object`, `percentile_cont ... WITHIN GROUP`, агрегат в чужой схеме и чужая колонка в `ORDER BY` внутри агрегата; проверить `go test ./internal/sqlguard -run TestRefuses`

## 2. Сквозная проверка на витрине

- [x] 2.1 Добавить в `TestAnalyticQueries` запрос со списком жанров фильма через `string_agg(DISTINCT ... ORDER BY ...)`, а также `array_agg`, `json_agg`/`jsonb_agg` и `bool_and`/`every`; проверить `go test ./internal/query -run TestAnalyticQueries` на поднятом стенде
- [x] 2.2 Прогнать `./scripts/check.sh` и убедиться, что все шаги гейта зелёные

## Workflow follow-up

- Заархивировать change после ревью и обновления основной спеки `query-guard`.
