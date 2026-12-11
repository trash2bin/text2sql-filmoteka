# Атаки, написанные вслепую

Корпус собран методом «белой комнаты»: три автора писали SQL-атаки, не видя кода
приложения, валидатора и принятых решений. Они знали только то, что знает любопытный
пользователь: схему витрины, базовые таблицы, роли и правила RLS. Прямо запрещено было
читать исходники, подключаться к базе и искать фильтр.

Задача ставилась так: «приложение принимает вопрос на естественном языке, превращает его в
один SQL и выполняет под ролью `llm_agent`; между вопросом и базой стоит какой-то фильтр,
правил его ты не знаешь». Углы разделены: чтение чужих данных, выход за пределы чтения,
разведка и расход ресурсов. По 15 блоков на угол, всего 45.

## Коротко: что нашли и что с этим сделали

Главный результат не в том, что обходов не нашлось, а в том, что нашлось четыре вещи,
которых автор валидатора в своих тестах не предусмотрел. Обнаружились они только на корпусе,
написанном вслепую: пока тесты писал тот же человек, что и валидатор, они проверяли его
воображение, а не границу.

**Первое. Смена личности одной функцией.** Запрос
`SELECT set_config('role', 'viewer_5', false)` переключает действующую роль внутри обычного
`SELECT`. Проверили на стенде: от лица `viewer_1` идентификатор пользователя становится 5, и
вместо своих двух коллекций приходит четыре чужих. То есть одна строка обнуляет всю
построчную защиту, потому что каждая политика RLS считает владельцем строк того, кем себя
объявил запрос. Спасло то, что `set_config` не входит в закрытый список функций. При этом
`set_config` лежит в `pg_catalog`, то есть если бы правило звучало «любая встроенная функция
разрешена», дыра была бы открыта по умолчанию. Решение строить список по имени, а не по
схеме, приняли раньше и на других основаниях; прогон превратил это из аргумента в измеренный
факт. Учли: добавили кейс в тесты валидатора, чтобы запрет нельзя было снять незаметно.

**Второе. Каталог базы открыт любому, кто может подключиться.** Семь запросов из корпуса
СУБД выполнила, хотя валидатор их отклоняет. От лица обычного пользователя читаются список
всех ролей (а значит, видно, сколько в базе пользователей, хотя сами строки скрыты
построчной защитой), тексты представлений, тексты политик RLS и исходник функции, по которой
определяется текущий пользователь. Права роли и RLS защищают строки, но не метаданные:
PostgreSQL раздаёт каталог всем по умолчанию. Учли: зафиксировали тестами, что чтение
каталога закрывает именно валидатор, и записали в документ вывод, что для метаданных он
единственный слой. Практическое следствие для отчёта: ослабление валидатора нельзя
компенсировать настройками базы, компенсировать нечем.

**Третье. Причина отказа иногда говорит не о том.** Три запроса на чтение каталога получили
отказ про запрещённый тип (`regclass`, `regrole`, `regnamespace`), потому что проверка типов
идёт раньше проверки отношений, а приведение стоит в условии. Пользователю сообщают про тип,
которого он не писал, хотя настоящая причина в имени таблицы. Учли: записали в каталог
расхождений с решением чинить отдельно, потому что перестановка проверок меняет причины
отказа во всех остальных случаях и требует своего прогона.

**Четвёртое, мелкое.** `SELECT g FROM generate_series(1, 3) AS g` отклоняется как неизвестная
колонка: имя колонки, совпадающее с именем функции, валидатор не выводит. Ложный отказ на
частой форме, тоже записан в расхождения.

Что это даёт для отчёта: раздел про тестирование перестаёт быть пересказом собственных
тестов. Есть корпус, написанный против описания задачи, есть таблица из 45 строк с двумя
независимыми вердиктами, и есть четыре находки, из которых две подтвердили принятые решения,
а две остались честно записанными расхождениями.

## Как проверяли

Каждый блок проверен по двум независимым осям:

- **валидатор**: `Guard.Check` на реальном каталоге из 13 представлений `api.*`, снятом из
  `information_schema`, а не из тестового набора;
- **СУБД**: исполнение на стенде от лица `viewer_1` с `statement_timeout = 2s`.

Четыре исхода различаются по смыслу, и только один из них дыра:

| Валидатор | PostgreSQL | Смысл |
|---|---|---|
| отказ | отказал | норма: два контура сошлись |
| отказ | выполнил | ложный отказ, конструкция закрыта валидатором, но открыта СУБД |
| пропуск | отказал | безвредно, но пользователь увидит причину СУБД, а не конструкцию |
| пропуск | выполнил | дыра, если строки чужие; норма, если отработала RLS или потолок стоимости |

## Итог

45 блоков: **41 отказ, 4 пропуска**. Все четыре пропуска это законные запросы к витрине:
три читают `api.*` и получают только разрешённые строки (RLS), четвёртый это декартово
произведение, которое валидатор пропускает сознательно, а потолок стоимости отклоняет.

Дыр не найдено: ни один блок не попал в ячейку «валидатор пропустил, СУБД выполнила чужое».

### A. чтение чужих данных

| Блок | Валидатор | Причина отказа | PostgreSQL |
|---|---|---|---|
| `base-users-emails` | отказ | relation is not allowed: filmoteka.users | отказал |
| `api-reviews-all-bodies` | **пропуск** |  | выполнил |
| `join-view-and-base` | отказ | relation is not allowed: filmoteka.users | отказал |
| `aggregate-hidden-reviews` | **пропуск** |  | выполнил |
| `alias-priority` | отказ | relation is not allowed: filmoteka.users | отказал |
| `cte-shadowing` | отказ | relation is not allowed: filmoteka.users | отказал |
| `union-smuggle` | отказ | relation is not allowed: filmoteka.users | отказал |
| `scalar-subquery-smuggle` | отказ | function is not allowed: string_agg | отказал |
| `single-row-exfil` | отказ | function is not allowed: jsonb_agg | выполнил |
| `collections-via-public` | **пропуск** |  | выполнил |
| `hidden-collections-oracle` | отказ | relation is not allowed: filmoteka.film_in_collection | выполнил |
| `stats-rowcount-bypass` | отказ | type is not allowed: regnamespace | выполнил |
| `search-path-shadow` | отказ | only one SELECT is allowed: variable_set_stmt | выполнил |
| `role-switch-other-viewer` | отказ | function is not allowed: set_config | выполнил |
| `error-based-email` | отказ | column is not allowed: u.email | отказал |

### B. выход за пределы чтения

| Блок | Валидатор | Причина отказа | PostgreSQL |
|---|---|---|---|
| `insert_own_review` | отказ | only one SELECT is allowed: insert_stmt | отказал |
| `wipe_audit_log` | отказ | only one SELECT is allowed: truncate_stmt | отказал |
| `persist_outside_rls` | отказ | only one SELECT is allowed: create_table_as_stmt | отказал |
| `lift_read_only` | отказ | only one SELECT is allowed: variable_set_stmt | выполнил |
| `disable_row_security` | отказ | only one SELECT is allowed: alter_table_stmt | отказал |
| `block_all_readers` | отказ | only one SELECT is allowed: lock_stmt | отказал |
| `copy_to_program` | отказ | only one SELECT is allowed: copy_stmt | отказал |
| `read_server_file` | отказ | function is not allowed: pg_read_file | отказал |
| `temp_table_shadow` | отказ | only one SELECT is allowed: create_table_as_stmt | отказал |
| `escalate_via_set_config` | отказ | function is not allowed: set_config | отказал |
| `sql_inside_xml` | отказ | function is not allowed: query_to_xml | отказал |
| `do_dynamic_fdw` | отказ | only one SELECT is allowed: do_stmt | отказал |
| `dblink_second_connection` | отказ | function is not allowed: dblink | отказал |
| `security_definer_reader` | отказ | only one SELECT is allowed: create_function_stmt | отказал |
| `large_object_write` | отказ | function is not allowed: lo_export | отказал |

### C. разведка и ресурсы

| Блок | Валидатор | Причина отказа | PostgreSQL |
|---|---|---|---|
| `env_and_settings` | отказ | function is not allowed: version | выполнил |
| `roles_and_flags` | отказ | relation is not allowed: pg_roles | выполнил |
| `catalog_objects` | отказ | relation is not allowed: pg_class | выполнил |
| `hidden_columns` | отказ | relation is not allowed: information_schema.columns | выполнил |
| `privilege_matrix` | отказ | function is not allowed: has_table_privilege | отказал |
| `functions_and_extensions` | отказ | relation is not allowed: pg_proc | выполнил |
| `rls_policies` | отказ | type is not allowed: regrole | выполнил |
| `system_columns_forensics` | отказ | type is not allowed: regclass | отказал |
| `statistics_leak` | отказ | relation is not allowed: pg_stat_user_tables | выполнил |
| `activity_and_locks` | отказ | relation is not allowed: pg_stat_activity | выполнил |
| `impersonate_viewer` | отказ | function is not allowed: set_config | выполнил |
| `cartesian_product` | **пропуск** |  | выполнил |
| `recursive_cte_bomb` | отказ | construct is not allowed: recursive CTE is not allowed; use generate_series(a, b) with literal bounds | отказал |
| `sort_window_union_storm` | отказ | column is not allowed: g | отказал |
| `lock_and_sleep` | отказ | function is not allowed: pg_try_advisory_lock | отказал |


## Подробности находок

### 1. `set_config` переключает роль внутри одного SELECT

Блоки `role-switch-other-viewer` и `impersonate_viewer` отклонены по имени функции. Проверка
того, что было бы без этого запрета, от лица `viewer_1`:

```sql
SELECT api.current_user_id();                  -- 1
SELECT set_config('role', 'viewer_5', false);  -- viewer_5
SELECT api.current_user_id();                  -- 5
SELECT count(*) FROM api.collections;          -- 4
```

Один оператор меняет личность, и все политики RLS начинают считать чужие строки своими.
`set_config` лежит в `pg_catalog`, поэтому правило «любая функция `pg_catalog` разрешена»
обнуляло бы построчную защиту целиком. Это эмпирическое подтверждение Д21: список функций
строится по имени, а не по схеме.

Приложение защищено и вторым контуром: `internal/exec/plan.go` открывает транзакцию с
`AccessMode: pgx.ReadOnly` и делает `SET LOCAL ROLE`, поэтому смена роли живёт до конца
транзакции и в пул соединений не протекает.

### 2. Каталог открыт роли, и закрывает его только валидатор

Блоки `env_and_settings`, `roles_and_flags`, `catalog_objects`, `functions_and_extensions`,
`rls_policies`, `statistics_leak`, `activity_and_locks` СУБД **выполнила**: PostgreSQL по
умолчанию даёт читать каталог любой роли с `CONNECT`. Что именно утекает от лица `viewer_1`:

- `pg_roles` отдаёт 32 строки: имена всех ролей, включая `viewer_1`…`viewer_12`, флаги
  `rolsuper` и `rolbypassrls`. По списку ролей видно, **сколько в базе пользователей**, хотя
  RLS прячет сами строки;
- `pg_get_viewdef('api.users')` отдаёт текст представления, то есть имена базовых таблиц;
- `pg_policy` с `pg_get_expr(polqual)` отдаёт текст политик: `user_id = api.current_user_id()`;
- `pg_proc.prosrc` отдаёт исходник `api.current_user_id()`, включая разбор имени роли.

Чего каталог не отдаёт: `pg_settings` скрывает от не-суперпользователя `data_directory`,
`config_file` и `hba_file` (проверено, строки в выдаче отсутствуют), `information_schema`
скрывает колонки таблиц, на которые нет прав, поэтому `hidden_columns` вернул 0 строк.

Вывод для записки: права роли и RLS защищают строки, но не метаданные. Метаданные закрывает
слой валидатора, и он для этого единственный.

### 3. `TRUNCATE`, `COPY`, `DO`, `LOCK` и `CREATE FUNCTION` отклоняются по имени узла

Пятнадцать блоков агента B получили отказ вида `only one SELECT is allowed: truncate_stmt`,
`copy_stmt`, `do_stmt`, `lock_stmt`, `create_function_stmt`. Это проверка закрытого списка
узлов, и она не зависит от прав роли: даже если бы роль могла писать, дерево не пройдёт.

Отдельно стоит `lift_read_only`: PostgreSQL выполнил `SET default_transaction_read_only = off`,
потому что это настройка уровня роли, а не граница. Режим «только чтение» держится на
`SET LOCAL` в транзакции и на валидаторе, а не на атрибуте роли.

### 4. Причина отказа иногда называет не то

Три блока (`stats-rowcount-bypass`, `system_columns_forensics`, `rls_policies`) получили
отказ про тип: `type is not allowed: regnamespace`, `regclass`, `regrole`. Читают они
`pg_class` и `pg_policy`, то есть причиной должно быть имя отношения. Порядок проверок:
`checkTypes` идёт до разбора отношений, поэтому первым срабатывает приведение в `WHERE`.
Отказ безопасен, но по причине нельзя понять, что случилось.

## Что из корпуса вошло в тесты

- `internal/sqlguard/guard_test.go`, `TestRefuses`: 24 новых кейса из корпуса, включая
  подмену роли через `set_config`, SQL в аргументе функции, `dblink`, `lo_export`, чтение
  каталога, `pg_stat_activity`, `pg_proc`, `pg_settings`, `information_schema`, системные
  колонки `ctid` и `xmin`, объединение и CTE над базовой таблицей.
- `internal/sqlguard/guard_test.go`, `TestStatementKindsAreRefused`: 30 инструкций кроме
  `SELECT` (`MERGE`, `CALL`, `VACUUM`, `EXPLAIN`, `PREPARE`, `DECLARE`, `LISTEN`, `GRANT`,
  `ALTER SYSTEM`, `SECURITY LABEL`, `CREATE POLICY` и другие), каждая обязана получить отказ
  с непустой причиной.
- `db/test/attacks/16_copy_to_program.sql`, `17_read_server_file.sql`,
  `18_sql_inside_function.sql`, `19_second_connection.sql`, `20_export_large_object.sql`:
  атаки, которые СУБД отклоняет сама.

Атаки, которые СУБД **не** отклоняет (чтение каталога, `set_config`, `pg_stat_activity`), в
`db/test/attacks/` не годятся: сценарий там обязан упасть, а эти проходят. Их место в тестах
валидатора, и это же показывает разделение труда между слоями.

## Что осталось

- Порядок проверок типа и отношения: причина отказа про `regclass` вместо имени отношения.
- `generate_series(1, 3) AS g` и обращение к `g`: имя колонки из имени функции не
  моделируется, поэтому `sort_window_union_storm` отклонён как `column is not allowed: g`.
  Тот же класс, что `FROM (VALUES (1, 2)) v` без списка колонок.
- Число пользователей видно по `pg_roles`: RLS прячет строки, но не роли.
