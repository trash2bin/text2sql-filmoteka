# Tasks

## 1. Роли и каркас провижининга

- [x] 1.1 Создать `db/provision/10_roles.sql`: роли `film_owner`, `llm_agent`, `viewer_<user_id>` для всех пользователей из `users`, `app_writer`; атрибуты, `CONNECTION LIMIT`, членства `GRANT viewer_N TO llm_agent WITH INHERIT FALSE, SET TRUE`. Проверка: `pg_roles` показывает ожидаемые атрибуты, `pg_has_role('llm_agent','viewer_5','SET')` = true, `'USAGE'` = false.
- [x] 1.2 Сделать файл идемпотентным через `DO`-блоки с проверками `pg_roles`/`pg_auth_members`. Проверка: два последовательных применения дают одинаковое состояние и не завершаются ошибкой.
- [x] 1.3 Написать `scripts/provision.sh`: проверка `server_version_num` в диапазоне `190000..199999`, применение файлов по порядку через `psql -v ON_ERROR_STOP=1`, ненулевой код при провале шага. Проверка: на базе с другой основной версией скрипт отказывается работать, при ошибке в шаге следующие файлы не применяются.
- [x] 1.4 Добавить в `Makefile` цель `provision`. Проверка: `make provision` дважды подряд завершается успешно.

## 2. Схема api и представления

- [x] 2.1 Создать `db/provision/20_api.sql`: схема `api` во владении `film_owner`, представления для фильмов, пользователей (без `email`), отзывов, списка просмотра и коллекций с `security_invoker = true`. Проверка: `pg_class.relowner` = `film_owner`, `reloptions` содержит `security_invoker=true` у каждого представления.
- [x] 2.2 Выдать ролям пользователей `USAGE` на `api` и `SELECT` на представления; на базовые таблицы — колоночные `SELECT` ровно на колонки, перечисленные в представлениях. Проверка: `has_column_privilege('viewer_5','filmoteka.users','email','SELECT')` = false, а по колонкам из представления — true.
- [x] 2.3 Закрыть лишнее: `REVOKE` на схему `public`, `TEMPORARY` и `CONNECT` на БД (кроме `llm_agent`), `EXECUTE` на функциях от `PUBLIC`, `ALTER DEFAULT PRIVILEGES` для будущих функций. Проверка: `has_schema_privilege('viewer_5','public','CREATE')` = false, `has_database_privilege('viewer_5','filmoteka','TEMPORARY')` = false, `pg_proc.proacl` не содержит `=X/`.

## 3. RLS и функция моста

- [x] 3.1 Создать `api.current_user_id()`: `SECURITY INVOKER`, `STABLE`, `PARALLEL SAFE`, разбор `current_user` по шаблону `^viewer_([0-9]+)$`, вызовы встроенных функций с явной схемой `pg_catalog`. Проверка: под `viewer_5` возвращает 5, под ролью без отображения — NULL, `proacl` не содержит `PUBLIC`.
- [x] 3.2 Включить `ENABLE` и `FORCE ROW LEVEL SECURITY` на пользовательских таблицах `filmoteka`. Проверка: `relrowsecurity` и `relforcerowsecurity` = true у каждой таблицы.
- [x] 3.3 Создать политики `FOR SELECT` с условием `user_id = api.current_user_id()`. Проверка: `viewer_5` и `viewer_6` через представления видят каждый только свои строки, а подмена `app.user_id` набора не меняет.

## 4. Журнал аудита

- [x] 4.1 Создать `db/provision/40_audit.sql`: схема `audit`, таблица `audit.query_audit` с полями времени, роли, пользователя, текста запроса, fingerprint, решения, слоя, причины, длительности и числа строк, индекс по времени. Проверка: `\d audit.query_audit` показывает все колонки и индекс.
- [x] 4.2 Выдать права: `INSERT` только `app_writer`, `SELECT` роли приложения, `UPDATE`/`DELETE` отозваны у всех. Проверка: вставка под `app_writer` проходит, под `llm_agent` и `viewer_5` — отказ, изменение и удаление — отказ.

## 5. Манифест и проверка прав

- [x] 5.1 Создать `db/provision/50_expectations.sql`: схема `access`, таблица `access.expected_privilege(role, object, privilege)`, заполнение базовым правилом (все представления `api` — `SELECT` для ролей пользователей) и исключениями. Проверка: таблица непуста, для `viewer_5` есть строка по каждому представлению.
- [x] 5.2 Написать `db/check/10_privileges.sql`: сравнение манифеста с фактическим состоянием через `has_*_privilege`, `pg_has_role`, `pg_roles`, `pg_class`, `pg_policies`, `pg_proc.proacl`; отчёт по классам; лишнее право — ошибка, недостающее — предупреждение. Проверка: на корректном стенде ноль ошибок; после ручного лишнего гранта — ошибка с ролью, объектом и правом; после ручного отзыва — предупреждение без ошибки.
- [x] 5.3 Написать `scripts/check-privileges.sh` с кодом возврата по наличию ошибок и добавить цель `check-privileges` в `Makefile`. Проверка: `make check-privileges` возвращает 0 на корректном стенде и ненулевой код при искусственном лишнем праве.

## 6. Приёмочные тесты-атаки

- [x] 6.1 Написать `db/test/attacks/*.sql`: сценарии под `llm_agent` с переключением на `viewer_N` — чтение базовых таблиц, чтение `public`, запись, DDL, переключение на чужую роль, `CREATE TEMP TABLE`, вызов неразрешённой функции. Проверка: каждый сценарий завершается отказом СУБД.
- [x] 6.2 Написать `scripts/run-db-tests.sh`: выполняет сценарии по одному и требует отказа, иначе тест провален; добавить цель `test-db` в `Makefile`. Проверка: `make test-db` зелёный на корректном стенде и красный, если временно выдать `viewer_5` право на базовую таблицу.

## 7. Интеграция и документация

- [x] 7.1 Прогнать стадию с нуля: `make reset`, `make provision`, `make check-privileges`, `make test-db`. Проверка: все три команды завершаются успешно, стенд на PostgreSQL 19.
- [x] 7.2 Создать `db/rollback/99_rollback.sql`: снятие грантов, удаление схем `api`, `audit`, `access` и ролей. Проверка: применение отката возвращает базу к состоянию до провижининга, повторное применение провижининга после отката снова проходит.
- [x] 7.3 Обновить `docs/decisions.md` и `docs/research/pg-access-model.md` фактическими именами ролей, схем и файлов. Проверка: каждое имя и путь из документации существует в репозитории или в базе.
