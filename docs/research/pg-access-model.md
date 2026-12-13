# Возможности PostgreSQL для разграничения доступа

Черновик-обзор. Здесь только то, что умеет СУБД, и пометки «берём / не берём / как
проверяем». Решения фиксируются в спеках, а не тут.

## 0. Версия и источники

- Актуальная стабильная ветка — **PostgreSQL 19** (`current`, релиз 19.0 2026-11-19,
  поддержка до 2031-11-19). Ветки 15–18 ещё поддерживаются, 14 — нет.
- Локальная копия документации 19 лежит в `.pgdocs/docs/19/` (каталог в `.gitignore`).
  Ссылки ниже вида `ddl-priv.txt:38` — на страницу этого каталога (`ddl-priv.html`) и
  строку её текстового дампа (`lynx -dump`); при обновлении копии номера строк плывут,
  название страницы — нет.
- Стенд в `deploy/docker-compose.yml` — `postgres:19`; при переходе с 17 пришлось перенести
  монтирование данных на `/var/lib/postgresql` (образы 18+ хранят данные в
  версионном подкаталоге) и пересоздать том.

## 1. Что вообще даёт СУБД

### 1.1 Роли и атрибуты

`CREATE ROLE` создаёт роль; роль с `LOGIN` может подключаться. Атрибуты:
`SUPERUSER`, `CREATEDB`, `CREATEROLE`, `INHERIT`/`NOINHERIT`, `REPLICATION`,
`BYPASSRLS`, `CONNECTION LIMIT`. Источник: `role-attributes.txt`.

Ключевое свойство: атрибуты роли **не наследуются** — их даёт только `SET ROLE` в
эту роль (`role-membership.txt:80`). Права на объекты, наоборот, наследуются по
членству.

| Атрибут | Что даёт | Нам |
|---|---|---|
| `SUPERUSER` | обход всех проверок прав, RLS, чтение файлов | только владелец объектов и миграции |
| `CREATEDB`/`CREATEROLE` | создание БД/ролей; `CREATEROLE` не даёт `BYPASSRLS` и не даёт прав созданной роли (`role-attributes.txt:90`) | только bootstrap |
| `LOGIN` | подключение | у входной роли да, у профилей нет |
| `NOINHERIT` | права членства не применяются автоматически | кандидат для gateway |
| `BYPASSRLS` | всегда обходит RLS (`ddl-rowsecurity.txt:38`) | не даём никому в рантайме |
| `CONNECTION LIMIT` | лимит одновременных соединений роли (`role-attributes.txt:73`) | защита от спама соединениями |

### 1.2 Членство в ролях: ADMIN / INHERIT / SET

`GRANT role TO member WITH ADMIN/INHERIT/SET` — три независимые опции
(`role-membership.txt:42`):

- `SET TRUE` — можно `SET ROLE` в эту роль; `SET FALSE` — нельзя вообще (ни напрямую,
  ни через цепочку);
- `INHERIT TRUE` — права роли доступны сразу, без `SET ROLE`;
- `ADMIN` — можно выдавать эту роль дальше.

Это готовый механизм для «gateway умеет стать только тем пользователем, которого
ему явно выдали, и по умолчанию его прав не имеет»: `GRANT agent_full TO agent_login
WITH INHERIT FALSE, SET TRUE`.

Проверять это в каталогах можно одной функцией: `pg_has_role(user, role, 'SET')`
(`functions-info.txt:285`), где `MEMBER` — членство вообще, `USAGE` — права доступны
без `SET ROLE`, `SET` — возможен `SET ROLE`.

`GRANT ... WITH INHERIT FALSE, SET FALSE` отключает роль полностью: ни `SET ROLE`, ни
наследования (`sql-set-role.txt`).

### 1.3 Привилегии на объекты

`GRANT`/`REVOKE` по типам объектов; список привилегий и их применимость — таблица в
`ddl-priv.txt` (раздел 5.9). Существенное:

- привилегии выдаются **на объект**, а не «на базу»: `SELECT` на таблицу, `USAGE` на
  схему, `EXECUTE` на функцию, `CONNECT` на БД;
- `SELECT` можно выдать на отдельные колонки (`GRANT SELECT (col1) ...`), но тогда
  `SELECT *` и `count(*)` работать не будут; колоночные привилегии есть только у
  `SELECT`/`INSERT`/`UPDATE`/`REFERENCES`, и колоночный `REVOKE` не работает, если
  выдана привилегия на всю таблицу (`sql-grant.txt`);
- **владелец объекта всегда имеет все права и всегда может их себе вернуть**
  (`ddl-priv.txt`: «owners are always treated as holding all grant options»);
- `REFERENCES` и `TRIGGER` опасны: они позволяют вызвать чужую функцию с правами
  владельца таблицы (`ddl-priv.txt`, описание привилегий) — не выдаём никогда;
- по умолчанию `PUBLIC` **не получает** прав на таблицы, колонки, последовательности,
  схемы; но получает `EXECUTE` на функции и процедуры, `USAGE` на языки и типы,
  `CONNECT`/`TEMPORARY` на БД (`ddl-priv.txt`, абзац «PostgreSQL grants privileges on
  some types of objects to PUBLIC by default»). Это значит: каждая новая функция
  по умолчанию исполняема кем угодно, пока не сделан `REVOKE EXECUTE ... FROM PUBLIC`;
- `ALTER DEFAULT PRIVILEGES` задаёт права для будущих объектов (в т.ч. per-schema и
  `FOR ROLE`), хранится в `pg_default_acl`. Тонкость: при создании объекта
  учитываются только default-привилегии **текущей** роли, а не наследуемых
  (`sql-alterdefaultprivileges.txt`) — то есть `FOR ROLE` должен указывать ровно ту
  роль, под которой выполняются миграции;
- `GRANT ... WITH GRANT OPTION` даёт право передавать привилегию дальше — в
  прикладной модели не нужно никому;
- в PG 19 появился `GRANTED BY` — указание, от чьего имени выполняется выдача прав
  (release notes 19).

### 1.4 Схемы и `public`

`USAGE` на схему — право «искать объекты» в ней, `CREATE` — создавать объекты.
`USAGE` **не** мешает видеть имена объектов через каталоги (`ddl-priv.txt`, описание
`USAGE`). В БД, созданных PG 15 и новее, у `PUBLIC` есть `USAGE` на `public`, а `CREATE`
есть только в БД, обновлённых с 14 и раньше (`ddl-schemas.txt`, раздел 5.11.4);
состояние конкретного стенда всё равно проверяется, а не предполагается.

`search_path` — просто список схем; схемы без `USAGE` молча игнорируются
(`runtime-config-client.txt:45`). Любой, кто имеет `CREATE` в схеме из чужого
`search_path`, может подменить объект и выполнить свой код (`ddl-schemas.txt:106`).
Отсюда правило: прикладной роли `search_path` фиксируется, чтобы неквалифицированное
имя не могло указать в чужую схему.

### 1.5 Row Level Security

- `ALTER TABLE ... ENABLE ROW LEVEL SECURITY`; без единой политики действует
  **default-deny**: не видно и нельзя изменить ничего (`ddl-rowsecurity.txt:31`).
- Политика: `FOR SELECT|INSERT|UPDATE|DELETE|ALL`, `TO role`, `USING (...)` (что
  видно), `WITH CHECK (...)` (что можно записать). `USING` без `WITH CHECK` неявно
  задаёт `WITH CHECK` тем же выражением.
- Несколько политик: `PERMISSIVE` объединяются через `OR`, `RESTRICTIVE` — через
  `AND` (`ddl-rowsecurity.txt:50`). `AS RESTRICTIVE` — способ добавить обязательное
  условие поверх разрешающих. Нужна хотя бы одна permissive-политика, иначе доступа
  нет (`sql-createpolicy.txt`).
- `USING` с `false`/`NULL` — строка молча не видна; `WITH CHECK` с `false`/`NULL` —
  ошибка (`sql-createpolicy.txt`).
- Обходят RLS: суперюзер, роль с `BYPASSRLS`, **владелец таблицы** — пока не включён
  `ALTER TABLE ... FORCE ROW LEVEL SECURITY` (`ddl-rowsecurity.txt:38`).
- Политика вычисляется до условий запроса; исключение — `leakproof`-функции, которые
  оптимизатор может выполнить раньше (`ddl-rowsecurity.txt:42`).
- Выражение политики исполняется с правами **того, кто выполняет запрос**;
  `SECURITY DEFINER`-функция внутри политики — способ дать ей доступ к данным, которых
  у пользователя нет (`ddl-rowsecurity.txt:44`).
- RLS **не** покрывает: `TRUNCATE` и `REFERENCES` (операции над таблицей целиком),
  проверки ссылочной целостности (всегда обходят RLS — потенциальный covert channel),
  `row_security = off` не выключает RLS, а превращает фильтрацию в ошибку
  (`ddl-rowsecurity.txt:206`, `runtime-config-client.txt:70`).
- Производительность: политика с подзапросами/функциями может создать гонки и
  утечки (`ddl-rowsecurity.txt:224`); простое `user_id = ...` предпочтительно.

### 1.6 Views

- `security_invoker = true` (опция `CREATE VIEW ... WITH (...)`, меняется через
  `ALTER VIEW`): права на базовые отношения проверяются от **пользователя view**, а не
  от владельца; RLS-политики тоже применяются к пользователю (`sql-createview.txt:127`,
  `:133`).
- Без этой опции view читает от имени владельца: RLS базовых таблиц не применяется к
  вызывающему — это главная ловушка «view как граница доступа».
- `security_barrier` — про порядок вычисления предикатов и утечки через функции,
  ортогонально `security_invoker`.
- Функции внутри view исполняются по своим правилам (`SECURITY INVOKER`/`DEFINER`), а
  `CURRENT_USER` в view всегда возвращает вызывающего (`sql-createview.txt:137`).
- `GRANT` на view не даёт прав на базовые таблицы, и наоборот — это две независимые
  проверки. Для `security_invoker`-view вызывающему нужны права и на view, и на
  базовые отношения (`sql-createview.txt:127`).
- View с одним элементом `FROM`, без агрегатов/`DISTINCT`/`GROUP BY`/`LIMIT`/`UNION`
  автоматически обновляем; для `SELECT`-only роли это неважно, но важно для
  проверки: «обновляемый view» + право `UPDATE` = запись (`sql-createview.txt:151`).

### 1.7 Функции

- `SECURITY DEFINER` — тело исполняется с правами владельца функции; `SECURITY
  INVOKER` — с правами вызывающего (по умолчанию).
- `EXECUTE` по умолчанию выдан `PUBLIC` → любая созданная функция доступна всем, пока
  не отозвана.
- Опасность `SECURITY DEFINER` — `search_path`: без фиксации (`SET search_path =
  pg_catalog, ...` в определении) функция может быть уведена на чужой объект.
- `SET`-клауза в `CREATE FUNCTION` позволяет зафиксировать параметры на время вызова.

### 1.8 Параметры сессии как контекст

- `SET`/`SET LOCAL`/`set_config(name, value, is_local)` — переменные сессии и
  транзакции; произвольные имена вида `app.user_id` разрешены без объявления.
- `ALTER ROLE ... SET param = value` (и `ALTER ROLE ... IN DATABASE ... SET`) задаёт
  значение по умолчанию для всех сессий роли; хранится в `pg_roles.rolconfig`.
- **Важно:** роль-специфичные значения применяются только при логине; `SET ROLE` и
  `SET SESSION AUTHORIZATION` их не применяют (`sql-alterrole.txt`, раздел
  `configuration_parameter`: «Role-specific variable settings take effect only at
  login»). Проверено на стенде: роль с `statement_timeout=1234ms`, `work_mem=7MB`,
  `default_transaction_read_only=on`, `search_path='api, pg_catalog'` после
  `SET LOCAL ROLE` показывает `0`, `4MB`, `off`, `"$user", public`. Значит при
  impersonation через `SET ROLE` лимиты и `search_path` надо выставлять явно в
  транзакции (`SET LOCAL`), а не рассчитывать на настройки роли.
- `GRANT SET ON PARAMETER x TO role` — право менять параметр, который иначе требует
  суперюзера (`ddl-priv.txt`, привилегия `SET`); появилось в PG 15.
- Любая роль может выставить произвольный пользовательский GUC без всяких прав:
  `set_config('app.user_id','7',false)` под непривилегированной ролью работает.
  Поэтому GUC — это **не** идентичность и не защита, а только перенос контекста
  (в аудит, в текст для модели).

### 1.9 Транзакция только для чтения

`default_transaction_read_only = on` запрещает в транзакции изменения не-временных
таблиц; `transaction_read_only` отражает текущий статус и меняется через
`SET TRANSACTION` (`runtime-config-client.txt:128`). Для impersonated-роли настройка
роли не сработает — только `SET TRANSACTION READ ONLY` в самой транзакции. Это
страховка про целостность, а не про конфиденциальность: читать чужие строки она
не мешает.

### 1.10 Ресурсные лимиты

| Параметр | Что делает | Per-role |
|---|---|---|
| `statement_timeout` | прерывает запрос по времени (`runtime-config-client.txt:168`) | да |
| `lock_timeout` | прерывает ожидание блокировки (`:190`) | да |
| `idle_in_transaction_session_timeout` | убивает сессию, висящую в открытой транзакции (`:200`) | да |
| `work_mem` | память на операцию до сброса во временные файлы (`runtime-config-resource.txt:98`) | да |
| `temp_file_limit` | лимит временных файлов на процесс (`:201`); меняется только суперюзером или с `SET`-привилегией | да, но выставляет админ |
| `max_parallel_workers_per_gather` | параллелизм одного узла (`:388`) | да |
| `CONNECTION LIMIT` | число соединений роли | атрибут роли |

Все они — про отказ, а не про разграничение: ценность в том, что «тяжёлый, но
разрешённый» запрос упирается в лимит, а не в железо.

### 1.11 Соединение

`pg_hba.conf` решает, кто и откуда подключается и каким методом аутентификации;
`CONNECT` на БД — отдельная проверка при подключении (`ddl-priv.txt`, привилегия
`CONNECT`). Для нас это способ физически запретить подключение под профилем
(нет `LOGIN`) и оставить ровно одну входную роль.

### 1.12 Интроспекция прав

Всё, что нужно для «проверить, что прав не больше обещанного», есть в самом PG:

- `has_table_privilege` / `has_column_privilege` / `has_schema_privilege` /
  `has_function_privilege` / `has_database_privilege` / `has_parameter_privilege` /
  `pg_has_role` — с необязательным первым аргументом «от имени какой роли проверять»
  (`functions-info.txt:214–285`);
- `pg_class.relacl`, `relowner`, `relrowsecurity`, `relforcerowsecurity`, `reloptions`
  — ACL, владелец, включён ли RLS, принудительный ли он, опции view;
- `pg_policies` — политики с `qual`/`with_check`/ролями/командой;
- `pg_default_acl`, `pg_roles.rolconfig`, `pg_roles`, `pg_auth_members`;
- `row_security_active(table)` — активен ли RLS для текущего пользователя в этом
  окружении (`functions-info.txt:292`);
- `pg_roles.rolconfig` — какие GUC заданы роли (`view-pg-roles.txt:79`);
- `information_schema.role_table_grants`, `table_privileges` — то же в SQL-стандартном
  виде;
- `pg_settings` — текущие значения параметров и их источник (файл, роль, сессия).

### 1.13 Аудит средствами PG

- `log_statement`, `log_min_duration_statement` — журнал сервера;
- `pgaudit` — расширение (не ядро), пишет объектные операции;
- триггеры и event triggers — могут писать в таблицу аудита, но требуют прав на
  создание триггеров и живут в той же БД;
- append-only достигается `REVOKE UPDATE, DELETE` на таблицу аудита у всех, кроме
  владельца.

Ограничение: аудит в PG не видит того, что не дошло до сервера (отказ валидатора,
отказ InputGuard), и не знает про модель. Поэтому прикладной аудит всё равно нужен.

### 1.14 Бэкап

`pg_dump`/`pg_restore` под суперюзером — воспроизводимость стенда и проверка, что
данные не «поплыли» между прогонами бенчмарка. `pg_dump` выставляет
`row_security = off` на время дампа (`runtime-config-client.txt:72`).

## 2. Как включается и чем проверяется

Что берём и что нет — в `docs/decisions.md`. Здесь только механика.

| Механизм | Как включаем | Как проверяем |
|---|---|---|
| Роль-владелец объектов | миграции под отдельной ролью, не суперюзер | `pg_class.relowner` |
| Входная роль приложения | `LOGIN`, без `SUPERUSER`/`CREATEDB`/`CREATEROLE`/`BYPASSRLS`, `CONNECTION LIMIT` | `pg_roles` |
| Профиль исполнения | `NOLOGIN`, `NOINHERIT`, `SELECT` только на `api.*` | `has_table_privilege` от имени роли |
| Членство | `GRANT agent_public, agent_full TO agent_login WITH INHERIT FALSE, SET TRUE` | `pg_auth_members`, `pg_has_role(...,'SET')` |
| `api.*` views | `security_invoker = true` | `pg_class.reloptions` |
| RLS на базовых таблицах | `ENABLE` + `FORCE` + политики | `relrowsecurity`, `relforcerowsecurity`, `pg_policies` |
| Схемы | `REVOKE` на `public`/`filmoteka`, `GRANT USAGE` только на `api` | `has_schema_privilege` |
| Функции | `REVOKE EXECUTE ... FROM PUBLIC` при создании | `pg_proc.proacl` |
| `search_path` | `ALTER ROLE app SET search_path TO api, pg_catalog` | `pg_roles.rolconfig` |
| Лимиты и read-only | `ALTER ROLE app SET` + `SET LOCAL` в каждой транзакции | `SHOW` внутри транзакции |
| Предикат профиля | `SECURITY INVOKER` функция `pg_has_role` без прав на таблицы | `pg_proc.prosecdef`, `proacl` |

## 3. Чего в PG нет и что из этого следует

- `CREATE ROLE IF NOT EXISTS` нет; `GRANT`/`REVOKE` не идемпотентны в смысле «уже
  выдано — не ошибка», а `REVOKE` несуществующего права — просто no-op.
- `CREATE POLICY` не имеет `IF NOT EXISTS`; `ALTER POLICY` меняет только выражения и
  роли, но не `AS RESTRICTIVE`/`FOR`.
- `CREATE OR REPLACE VIEW` есть, но `security_invoker` сохраняется только при явном
  указании в `WITH (...)`.
- Значит идемпотентность — это свойство **нашего** слоя миграций: либо версионированные
  файлы, которые применяются один раз, либо `DO`-блоки с проверками каталогов.

## 4. Проверка «прав ровно столько, сколько обещано»

Проверка выполняется при старте приложения и после каждой миграции. Расхождение:
фактические права **больше** описанных в конфиге — ошибка (не обслуживаем), **меньше** —
предупреждение (обслуживаем, но пишем warning). Минимальный набор утверждений:

1. входная роль: `rolsuper = false`, `rolcreaterole = false`, `rolcreatedb = false`,
   `rolbypassrls = false`, `rolreplication = false`;
2. у входной роли нет прямых прав на `filmoteka.*` и `public.*`;
3. у входной роли нет `CREATE` ни на одной схеме;
4. у профиля нет прав, кроме `SELECT` на разрешённые view и колонки, перечисленные в
   них; личная таблица не выдана публичному профилю ни представлением, ни колонками;
5. все view в `api` имеют `security_invoker=true`;
6. на всех базовых таблицах `relrowsecurity` и `relforcerowsecurity` = true, и есть
   хотя бы одна политика на каждую;
7. ни у кого, кроме владельца, нет `EXECUTE` на функциях в `filmoteka`/`public`;
8. `search_path` входной роли не содержит `public` и `filmoteka`, а у профиля нет
   `rolconfig` вообще (настройки impersonated-роли не применяются — проверять нечего);
9. `default_transaction_read_only`, `row_security`, `statement_timeout` выставлены в
   транзакции явно — проверять на живой транзакции (`SHOW`), а не по каталогу;
10. у входной роли `pg_has_role(agent_login, 'agent_full', 'SET')` = true и
    `pg_has_role(agent_login, 'agent_full', 'USAGE')` = false — то есть стать можно,
    унаследовать нельзя.

## 5. Что PG не даёт

Проверено на стенде (PG 19.0, роль без прав на схему `filmoteka`):

| Вопрос | Результат |
|---|---|
| Видны ли имена таблиц и колонок чужой схемы? | **Да**: `pg_class`/`pg_attribute` показали 40 отношений и 104 колонки `filmoteka` |
| Видно ли то же через `information_schema`? | Нет: `information_schema.tables` вернул 0 — он фильтрует по привилегиям |
| Читаются ли данные без `USAGE` на схему? | Нет: `permission denied for schema filmoteka` |
| Виден ли текст чужих запросов в `pg_stat_activity`? | Нет: `<insufficient privilege>` в колонках `query`/`usename`/`datname` |
| Можно ли подменить имя таблицы временной? | **Да**: `CREATE TEMP TABLE films` перекрывает `films` при `search_path = api, public` — `pg_temp` ищется первым для отношений; у `PUBLIC` по умолчанию есть `TEMPORARY` на БД |
| Можно ли создавать объекты в `public`? | Нет: `CREATE` на `public` у `PUBLIC` отозван (PG 15+), `USAGE` — есть |

Выводы: схему и имена колонок спрятать средствами прав нельзя — только отсутствием
данных в БД или фильтрацией того, что мы показываем модели. Временные таблицы надо
закрывать `REVOKE TEMPORARY ON DATABASE ... FROM PUBLIC`, а неквалифицированные имена
в исполняемом SQL — запрещать (они всё равно запрещены валидатором).

### View и RLS: что реально видит имперсонированная роль

Таблица `api4.t` с двумя строками (`user_id` 1 и 2), политика `USING (user_id = 1)`,
владелец таблицы и view — обычная роль `owner4` (не суперюзер), читает `probe4`:

| Конфигурация | Строк видно |
|---|---|
| view без `security_invoker`, без `FORCE ROW LEVEL SECURITY` | **2 — утечка** |
| view без `security_invoker`, с `FORCE ROW LEVEL SECURITY` | 1 |
| view с `security_invoker = true` | 1 |
| напрямую из таблицы с колоночным грантом | 1; `SELECT secret` → `permission denied` |

То есть view «от владельца» — не автоматическая граница: без `FORCE` он отдаёт всё,
что видит владелец. Безопасные комбинации две: `security_invoker = true` + RLS на
базовых таблицах, либо view от владельца + `FORCE` (и тогда граница — выражение
`WHERE` внутри view, а не RLS вызывающего).

### Чем нельзя управлять из сессии

`pg_settings.context` на стенде: `temp_file_limit` — `superuser`, всё остальное из
нашего набора (`statement_timeout`, `work_mem`, `lock_timeout`,
`idle_session_timeout`, `idle_in_transaction_session_timeout`,
`default_transaction_read_only`, `transaction_read_only`, `row_security`,
`search_path`, `max_parallel_workers_per_gather`) — `user`, то есть переопределяемо
из сессии. Проверено также, что `BEGIN READ ONLY` снимается командой
`SET TRANSACTION READ WRITE` до первой записи. Значит read-only и таймауты —
страховка от аварий, а не граница: граница — отсутствие прав.

## 6. Что уже проверено на стенде

Прогон от 2026-12-03, `safe-text2sql-postgres` (PG 19.0, роль `lab`):

- `current_user` меняется при `SET LOCAL ROLE`, `session_user` остаётся входной ролью;
- `ALTER ROLE ... SET` **не** применяется после `SET ROLE`: роль с
  `statement_timeout=1234ms`, `work_mem=7MB`, `default_transaction_read_only=on`,
  `search_path='api, pg_catalog'` показывает под `SET LOCAL ROLE` значения `0`,
  `4MB`, `off`, `"$user", public`;
- любая роль может записать `app.user_id` через `set_config` — GUC не идентичность;
- `ALTER ROLE ... SET` применяется при логине обычной роли (`statement_timeout=1234ms`,
  `search_path` видны), но не после `SET ROLE`;
- `ALTER ROLE x SET search_path = 'api, pg_catalog'` даёт **один** элемент с запятой
  внутри (`rolconfig` = `{"search_path=\"api,pg_catalog\""}`, `current_schemas(false)` =
  `{}`). Списочные параметры задаются без кавычек: `ALTER ROLE x SET search_path TO
  api, pg_catalog`.

## 7. Где что лежит

Решения и отклонённые варианты — `docs/decisions.md`. Чужие подходы и инструменты —
`docs/research/prior-art.md`. Этот файл — только справка о возможностях PostgreSQL.
