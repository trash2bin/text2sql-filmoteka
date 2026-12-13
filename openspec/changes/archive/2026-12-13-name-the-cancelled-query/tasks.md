## 1. Классификация причины

- [x] 1.1 `exec.Reason(ctx, err)`: `context.Canceled` → `cancelled`,
      `context.DeadlineExceeded` → `timeout`, затем `ctx.Err()` с тем же разбором, затем
      код SQLSTATE. Проверка: `go test ./internal/exec -run TestReason -v`.
- [x] 1.2 Таблица причин в `runner_test.go` дополняется случаями с контекстом: отмена,
      истёкший срок, `57014` при живом контексте, `57014` при отменённом.
      Проверка: тот же прогон.
- [x] 1.3 Вызовы `exec.Reason` в `internal/querytool/provider.go`, `internal/querytool/plan.go`
      и `internal/api/api.go` передают контекст. Проверка: `go build ./...`.

## 2. Тесты на стенде

- [x] 2.1 `TestQueryContextCanceled` ожидает `cancelled` вместо `database unavailable`.
      Проверка: `REQUIRE_STAND=1 go test ./internal/exec -run TestQueryContextCanceled -v`.
- [x] 2.2 Новый случай с истёкшим сроком: `context.WithTimeout` на 150 мс против долгого
      запроса даёт `timeout`. Проверка: `REQUIRE_STAND=1 go test ./internal/exec -run
      TestQueryDeadlineExceeded -v`.
- [x] 2.3 `TestQueryStatementTimeout` (существующий) по-прежнему даёт `statement timeout`:
      контекст жив, сработал предел СУБД. Проверка: тот же пакет.

## 3. Документация

- [x] 3.1 Решение в `docs/decisions.md` следующим номером: класс берётся из контекста и
      кода ошибки, порядок источников, почему текст сообщения не разбирается и почему
      внешняя отмена не отделяется. Проверка: в спеке и в коде причина описана так же.
- [x] 3.2 `docs/architecture.md`: в разделе про аудит — перечень классов причины слоя
      `database` и правило про отмену. Проверка: перечень совпадает с кодом.

## 4. Гейт

- [x] 4.1 `./scripts/check.sh` зелёный: 35 сценариев стенда, `-race`, `vet`, `gofmt`,
      `openspec validate --all --strict`. Проверка: вывод гейта без ошибок.
