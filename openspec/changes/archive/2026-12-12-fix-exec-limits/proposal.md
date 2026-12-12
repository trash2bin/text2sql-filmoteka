# Proposal

## Why

Пределы времени уходят в `SET LOCAL` целыми миллисекундами. Значение короче
миллисекунды превращалось в ноль, а ноль в PostgreSQL означает «без предела»: предел
защиты отключался сам, молча, и запрос жил до конца. Это нашлось тестами пакета `exec`:
`Timeout: 500µs` давал `statement_timeout = 0`, и восьмикратное произведение по витрине
не прерывалось.

## What Changes

- `exec.New` требует минимум миллисекунду для `Timeout` и `LockTimeout`.
- Тесты `exec` появились вообще: раньше пакет проверялся только сквозными со стендом.

## Capabilities

### New Capabilities

Нет.

### Modified Capabilities

- `db-access-boundary`: предел короче миллисекунды отвергается на старте, а не
  превращается в «без предела».

## Impact

- `internal/exec/runner.go`, `internal/exec/runner_test.go`.
- `docs/decisions.md`.
