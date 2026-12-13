# Tasks

## 1. Провижининг и права

- [x] 1.1 Добавить шаг `db/provision/60_dialog.sql`: схема `dialog`, таблицы
      `conversation` и `session`, владелец `film_owner`, права `USAGE`, `SELECT`,
      `INSERT`, `UPDATE` только у `film_admin`. Проверка: `./scripts/provision.sh` дважды
      подряд проходит без ошибок, `\dt dialog.*` показывает владельца.
- [x] 1.2 Дополнить `db/provision/50_expectations.sql` строками манифеста по схеме
      `dialog`. Проверка: `./scripts/check-privileges.sh` — 0 ошибок, 0 предупреждений.
- [x] 1.3 Дополнить `db/check/10_privileges.sql`: владелец схемы и таблиц, отсутствие
      прав у `agent_login`, `agent_public`, `agent_full` и `PUBLIC`. Проверка: отчёт
      содержит строку по `dialog`; выданный вручную грант профилю ломает проверку.
- [x] 1.4 Добавить сценарий атаки `db/test/attacks/23_dialog_schema.sql`: под
      `agent_public` чтение `dialog.conversation` отклоняется с `42501`. Проверка:
      `./scripts/run-db-tests.sh` — 40 сценариев, 0 провалов.
- [x] 1.5 Дополнить `db/rollback/99_rollback.sql` удалением схемы `dialog`. Проверка:
      откат проходит, повторный провижининг возвращает схему и права.

## 2. Хранилище диалогов

- [x] 2.1 Пакет `internal/dialogue`: `CreateConversation`, `LoadConversation`,
      `ListConversations` на пуле `film_admin`. Проверка: `TestCreateAndLoad`,
      `TestListConversations` против стенда.
- [x] 2.2 `CommitTurn`, `LoadState`, `LoadHistory` с условием «`CommitSeq` больше
      сохранённого»: повтор фиксации не дописывает сообщения. Проверка:
      `TestCommitTurnAppendsHistory`, `TestCommitTurnReplayIsNoop`.
- [x] 2.3 Порядок истории при нескольких сессиях одного диалога. Проверка:
      `TestHistoryOrderAcrossSessions`.
- [x] 2.4 Обрезка истории по пределу при дописывании, последнее сообщение сохраняется
      всегда. Проверка: `TestHistoryIsTrimmed`, `TestLastMessageSurvivesTrim`.

## 3. Настройки, сборка, прогон вопроса

- [x] 3.1 `internal/config`: `DIALOG_HISTORY_TOKENS` (по умолчанию 50000), отказ старта
      на нечисловом значении, строка в `.env.example`. Проверка: `TestDialogHistoryLimit`.
- [x] 3.2 `cmd/server/main.go`: хранилище диалогов на пуле `film_admin` встраивается в
      общий набор хранилищ, остальные интерфейсы остаются в памяти. Проверка: сервер
      стартует на стенде, в логе видны оба хранилища, вопрос отвечает.
- [x] 3.3 `query.Service.Ask`: создавать строку диалога до старта сессии, передавать ядру
      `ConversationID` и владельца, сверять
      профиль диалога с `AGENT_ROLE`, при расхождении начинать новый диалог, отдавать
      идентификатор диалога в ответе. Проверка: `TestSecondQuestionSeesTheFirst`,
      `TestProfileChangeStartsNewDialog`.
- [x] 3.4 История не исполняется повторно: прогон со вторым вопросом делает один вызов
      тула и одну запись журнала. Проверка: `TestHistoryIsNotExecuted`.
- [x] 3.5 `internal/audit`: `ConversationID` в `Entry` и `Record`, `Recent` принимает
      фильтр по диалогу. Проверка: `TestRecentFiltersByDialog`.

## 4. API

- [x] 4.1 Cookie диалога: чтение, постановка при отсутствии, `HttpOnly`, `SameSite=Lax`.
      Проверка: `TestAskSetsDialogCookie`, `TestAskKeepsDialogCookie`.
- [x] 4.2 Маршрут `POST /api/dialog`: новый идентификатор, ротация cookie. Проверка:
      `TestNewDialogRotatesCookie`.
- [x] 4.3 `GET /api/audit?dialog=`: выборка по диалогу, сочетание с фильтром профиля.
      Проверка: `TestAuditFiltersByDialog`.
- [x] 4.4 Тело запроса с идентификатором диалога игнорируется. Проверка:
      `TestBodyDialogIsIgnored`.

- [x] 4.5 `GET /api/dialog`: адрес разговора из cookie без создания нового. Проверка:
      `TestDialogAddress`.

## 5. Интерфейс

- [x] 5.1 `web/src/api.ts`: `getDialog()`, `newDialog()`, `dialog_id` в кадре ответа,
      фильтр журнала по диалогу; `mock.ts` отвечает тем же контрактом. Проверка:
      `npm run typecheck`.
- [x] 5.2 `useConversation`: массив реплик текущего диалога и `newDialog()`; ответ
      встречного вопроса продолжает реплику, а не начинает новую. Проверка: `npm run
      typecheck`, ручной прогон в браузере.
- [x] 5.3 `site/AssistantPanel.tsx`: лента реплик и кнопка «новый диалог». Проверка:
      два вопроса подряд видны в ленте, кнопка очищает её.
- [x] 5.4 `/chat`: история фильтруется по текущему диалогу. Проверка: после «нового
      диалога» история пустеет, прежние записи находятся по фильтру диалога.
- [x] 5.5 Проверить в браузере живой диалог: «покажи фильмы 2010 года», затем «а теперь
      год и режиссёра трёх верхних» — второй вопрос отвечает по первому. Проверка:
      скриншот в `.playwright-mcp/`.

## 6. Документы и общий прогон

- [x] 6.1 `docs/decisions.md` — новое решение о диалоге, cookie, хранении и пределе;
      `docs/architecture.md` — раздел о хранении разговора; `web/README.md` — маршруты и
      поведение ленты. Проверка: документы описывают то, что сделано в 1–5.
- [x] 6.2 `./scripts/check.sh` — зелёный: спеки, провижининг, права, сценарии, тесты под
      `-race`, сборка фронта.

## Workflow follow-up

- Заархивировать `shrink-role-zoo` до архивации этого change: дельты меняют одни и те же
  требования `query-api` и `query-audit`.
- Пересобрать стенд и снять скриншоты после архивации.
