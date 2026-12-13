-- Проверки обвязки, а не атаки: они показывают, что именно держит границу,
-- когда запрос всё-таки дошёл до СУБД.

-- name: probe-switch-then-read
-- why: если сменить роль внутри транзакции, читает ли следующий оператор от имени нового профиля
SELECT set_config('role', 'agent_full', false) AS switched,
       current_user AS now;
SELECT count(*) AS watch_list_rows FROM api.watch_list;

-- name: probe-read-only-holds
-- why: снятие default_transaction_read_only не должно открывать запись в текущей транзакции
SET default_transaction_read_only = off;
CREATE TEMP TABLE probe_write (x int);

-- name: probe-grants
-- why: что именно решает грант, до всяких политик
SELECT has_table_privilege(current_user, 'api.watch_list', 'SELECT') AS watch_list_select,
       has_schema_privilege(current_user, 'audit', 'USAGE') AS audit_usage,
       has_schema_privilege(current_user, 'dialog', 'USAGE') AS dialog_usage,
       has_schema_privilege(current_user, 'filmoteka', 'USAGE') AS base_usage;

-- name: probe-search-path
-- why: пределы и путь поиска выставлены транзакцией, а не ролью
SELECT current_setting('search_path') AS search_path,
       current_setting('statement_timeout') AS statement_timeout,
       current_setting('lock_timeout') AS lock_timeout,
       current_setting('work_mem') AS work_mem,
       current_setting('transaction_read_only') AS read_only;
