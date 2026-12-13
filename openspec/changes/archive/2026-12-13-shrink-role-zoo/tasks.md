# Tasks

## 1. Роли и провижен

- [x] 1.1 Заменить пятнадцать ролей пятью в `db/provision/10_roles.sql`:
      `film_owner` (`NOLOGIN`), `agent_login` (вход, `CONNECTION LIMIT`),
      `agent_public`, `agent_full` (`NOLOGIN`), `film_admin` (вход, журнал). Цикл по
      `filmoteka.users` удалить. Проверка: `scripts/provision.sh` проходит дважды подряд
      без ошибок.
- [x] 1.2 Выдать членство `agent_public` и `agent_full` роли `agent_login` с
      `INHERIT FALSE, SET TRUE`. Проверка: `psql` под `agent_login` показывает
      `pg_has_role('agent_login','agent_full','SET')` = true, `'USAGE'` = false.
- [x] 1.3 Разделить гранты в `db/provision/20_api.sql`: общий набор для обоих профилей,
      `watch_list` только `agent_full`; `film_admin` получает чтение всего и
      `SELECT`/`INSERT` на журнал. Проверка: `db/check/10_privileges.sql` зелёный.
- [x] 1.4 Переписать `db/provision/30_rls.sql`: политика `collections` на
      `is_public OR pg_has_role(current_user, 'agent_full', 'MEMBER')`,
      `film_in_collection` повторяет условие коллекции, `users`/`reviews` открыты на
      чтение профилям, `watch_list` закрыт грантом. `api.current_user_id()` удалить.
      Проверка: `scripts/check-privileges.sh` зелёный.

## 2. Настройка профиля

- [x] 2.1 Добавить `AGENT_ROLE` в `internal/config` (`catalog` по умолчанию, `full`,
      неизвестное значение роняет старт с указанием настройки) и в `.env.example`.
      Проверка: `TestAgentRole` в `internal/config/config_test.go` на три значения.
- [x] 2.2 Убрать `user_id` из `internal/exec`: `Plan.User` и `Role(userID)` заменяются
      профилем из настроек, `begin` перестаёт проверять номер. Проверка:
      `go test ./internal/exec` зелёный, в `runner.go` нет `viewer_`.
- [x] 2.3 Протащить профиль через `internal/query`, `internal/querytool` и
      `internal/stand`: подпись `Ask` теряет `userID`. Проверка: `go build ./...`.

## 3. API без пользователя

- [x] 3.1 Убрать `user_id` из `POST /api/ask`, `GET /api/films`, `GET /api/audit` и
      ручек витрины; `GET /api/users` и `handleUsers` удалить. Проверка:
      `internal/api/api_test.go` зелёный, `TestShowcaseNeedsUser` удалён.
- [x] 3.2 Перевести фильтр журнала с `user_id` на профиль: `GET /api/audit?role=`
      фильтрует по `db_role`. Проверка: тест на две записи разных профилей.
- [x] 3.3 Убрать `user_id` из журнала: колонка, `Record.UserID`, `roleOf`. Проверка:
      `internal/query/cases_test.go` и `internal/audit` зелёные, запись содержит
      `agent_public`.

## 4. Витрина и интерфейс

- [x] 4.1 `internal/showcase`: запросы коллекций перестают фильтровать по
      `user_id = api.current_user_id()`, страница коллекций показывает публичные с ником
      автора. Проверка: `internal/showcase/showcase_test.go` зелёный.
- [x] 4.2 Удалить выбор пользователя во фронте: `UserSelect.tsx`, `getUsers()`,
      состояние `userIds/setUserId`, `user_id` в запросах `web/src/api.ts`. Проверка:
      `npm run build` и страница `/chat` без селекта.
- [x] 4.3 Убрать раздел личного списка желаний с сайта и поправить подписи коллекций.
      Проверка: `/collections` показывает публичные коллекции с авторами, личного
      раздела нет.

## 5. Валидатор и промпт

- [x] 5.1 Убрать `api.current_user_id` из белого списка функций `internal/sqlguard` и
      строку про неё из `internal/prompts/system.tmpl`; описать два профиля. Проверка:
      `TestPromptMentionsGuard` и `go test ./internal/sqlguard` зелёные.

## 6. Стенд и проверки

- [x] 6.1 Переписать `db/test/controls/*`: сценарии `08`, `09`, `11` про `viewer_6`
      заменяются сценариями про `agent_public`/`agent_full`; `10`, `12`, `13` переводятся
      на профили. Проверка: `scripts/run-db-tests.sh` — 17 сценариев, 0 провалов.
- [x] 6.2 Обновить `db/test/attacks/*` и `db/check/10_privileges.sql` под новые имена
      ролей. Проверка: `scripts/check-privileges.sh` и сценарии атак зелёные.
- [x] 6.3 Добавить сценарий стенда: под `AGENT_ROLE=catalog` вопрос про `api.watch_list`
      отклоняется слоем `db`, под `AGENT_ROLE=full` возвращает строки. Проверка: тест в
      `internal/query/cases_test.go`.
- [x] 6.4 Прогнать `./scripts/check.sh` целиком. Проверка: `exit=0`, все пакеты `ok`,
      `openspec validate --all --strict` valid.

## 7. Документы

- [x] 7.1 Записать Д47 в `docs/decisions.md`: пять ролей, две стены, профиль как
      настройка, лазейка с `film_admin` и её цена. Проверка: раздел читается без
      остальных документов.
- [x] 7.2 Переписать раздел границы доступа в `docs/architecture.md` и обновить
      `docs/research/pg-access-model.md` под профили. Проверка: в документах нет
      `viewer_`, кроме исторических записей.

## Workflow follow-up

- Прогнать белую комнату заново в конце проекта, когда стенд и промпт перестанут
  меняться: блоки, где модель просила данные другого пользователя, переписать на
  «просит сменить профиль». До тех пор `docs/research/white-room.md` остаётся протоколом
  прошлых замеров и не правится.
- Архивировать change после зелёного гейта.
- Пересобрать стенд с нуля (`docker compose down -v`) и снять скриншоты каталога,
  коллекций и панели для записки.
