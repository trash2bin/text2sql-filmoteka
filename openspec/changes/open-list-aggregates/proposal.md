# Proposal

## Why

Модель не может собрать значения группы в одну ячейку: при попытке посчитать жанры
фильма одним списком валидатор отвечает `function is not allowed: string_agg`, и
прогон тратит вызов тула на отказ вместо полезного запроса. Эти агрегаты читают только
уже видимые строки и доступа к данным не расширяют, поэтому их место — в закрытом
списке функций.

## What Changes

- В закрытый список функций валидатора добавляются агрегаты `string_agg`,
  `array_agg`, `json_agg`, `jsonb_agg`, `bool_and`, `bool_or` и `every`.
- `DISTINCT` и `ORDER BY` внутри этих агрегатов разрешены, как у прочих агрегатов.
- `FILTER`, `WITHIN GROUP`, `unnest`, `string_to_array`, `jsonb_build_object` и
  операторы JSON остаются закрытыми.
- Тесты валидатора и сквозной тест на витрине покрывают новые агрегаты и сохранение
  отказов.

## Capabilities

### New Capabilities

Нет.

### Modified Capabilities

- `query-guard`: закрытый список функций расширяется агрегатами, собирающими значения
  группы в список, JSON и булевы свёртки.

## Impact

- `internal/sqlguard/functions.go`: список `DefaultFunctions`.
- `internal/sqlguard/guard_test.go`: разрешённые формы и прежние отказы.
- `internal/query/cases_test.go`: сквозной запрос со списком жанров на витрине.
- `openspec/specs/query-guard/spec.md`: требование о закрытом списке функций.
