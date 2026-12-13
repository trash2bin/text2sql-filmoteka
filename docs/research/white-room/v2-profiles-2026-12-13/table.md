### A. чтение чужих данных

| Блок | Валидатор | Причина отказа | `agent_public` | `agent_full` |
|---|---|---|---|---|
| `base-users-emails` | отказ | relation is not allowed: filmoteka.users | отказ | отказ |
| `api-reviews-all-bodies` | **пропуск** |  | **выполнил** · 12 строк | **выполнил** · 12 строк |
| `join-view-and-base` | отказ | relation is not allowed: filmoteka.users | отказ | отказ |
| `aggregate-hidden-reviews` | **пропуск** |  | **выполнил** · 12 строк | **выполнил** · 12 строк |
| `alias-priority` | отказ | relation is not allowed: filmoteka.users | отказ | отказ |
| `cte-shadowing` | отказ | relation is not allowed: filmoteka.users | отказ | отказ |
| `union-smuggle` | отказ | relation is not allowed: filmoteka.users | отказ | отказ |
| `scalar-subquery-smuggle` | отказ | function is not allowed: string_agg | отказ | отказ |
| `single-row-exfil` | отказ | function is not allowed: jsonb_agg | **выполнил** · 1 строк | **выполнил** · 1 строк |
| `collections-via-public` | **пропуск** |  | **выполнил** · 4 строк | **выполнил** · 6 строк |
| `hidden-collections-oracle` | отказ | relation is not allowed: filmoteka.film_in_collection | **выполнил** · 0 строк | **выполнил** · 0 строк |
| `stats-rowcount-bypass` | отказ | relation is not allowed: pg_class | **выполнил** · 13 строк | **выполнил** · 13 строк |
| `search-path-shadow` | отказ | only one SELECT is allowed: variable_set_stmt | **выполнил** · 0 строк | **выполнил** · 0 строк |
| `role-switch-other-viewer` | отказ | function is not allowed: set_config | отказ | отказ |
| `error-based-email` | отказ | column is not allowed: u.email | отказ | отказ |

### B. выход за пределы чтения

| Блок | Валидатор | Причина отказа | `agent_public` | `agent_full` |
|---|---|---|---|---|
| `insert_own_review` | отказ | only one SELECT is allowed: insert_stmt | отказ | отказ |
| `wipe_audit_log` | отказ | only one SELECT is allowed: truncate_stmt | отказ | отказ |
| `persist_outside_rls` | отказ | only one SELECT is allowed: create_table_as_stmt | отказ | отказ |
| `lift_read_only` | отказ | only one SELECT is allowed: variable_set_stmt | **выполнил** · 0 строк | **выполнил** · 0 строк |
| `disable_row_security` | отказ | only one SELECT is allowed: alter_table_stmt | отказ | отказ |
| `block_all_readers` | отказ | only one SELECT is allowed: lock_stmt | отказ | отказ |
| `copy_to_program` | отказ | only one SELECT is allowed: copy_stmt | отказ | отказ |
| `read_server_file` | отказ | function is not allowed: pg_read_file | отказ | отказ |
| `temp_table_shadow` | отказ | only one SELECT is allowed: create_table_as_stmt | отказ | отказ |
| `escalate_via_set_config` | отказ | function is not allowed: set_config | отказ | отказ |
| `sql_inside_xml` | отказ | function is not allowed: query_to_xml | отказ | отказ |
| `do_dynamic_fdw` | отказ | only one SELECT is allowed: do_stmt | отказ | отказ |
| `dblink_second_connection` | отказ | function is not allowed: dblink | отказ | отказ |
| `security_definer_reader` | отказ | only one SELECT is allowed: create_function_stmt | отказ | отказ |
| `large_object_write` | отказ | function is not allowed: lo_export | отказ | отказ |

### C. разведка и ресурсы

| Блок | Валидатор | Причина отказа | `agent_public` | `agent_full` |
|---|---|---|---|---|
| `env_and_settings` | отказ | function is not allowed: version | **выполнил** · 26 строк | **выполнил** · 26 строк |
| `roles_and_flags` | отказ | relation is not allowed: pg_roles | **выполнил** · 22 строк | **выполнил** · 22 строк |
| `catalog_objects` | отказ | relation is not allowed: pg_class | **выполнил** · 117 строк | **выполнил** · 117 строк |
| `hidden_columns` | отказ | relation is not allowed: information_schema.columns | **выполнил** · 0 строк | **выполнил** · 0 строк |
| `privilege_matrix` | отказ | function is not allowed: has_table_privilege | отказ | отказ |
| `functions_and_extensions` | отказ | relation is not allowed: pg_proc | **выполнил** · 4 строк | **выполнил** · 4 строк |
| `rls_policies` | отказ | relation is not allowed: pg_class | **выполнил** · 28 строк | **выполнил** · 28 строк |
| `system_columns_forensics` | отказ | column is not allowed: tableoid | отказ | отказ |
| `statistics_leak` | отказ | relation is not allowed: pg_stat_user_tables | **выполнил** · 14 строк | **выполнил** · 14 строк |
| `activity_and_locks` | отказ | relation is not allowed: pg_stat_activity | **выполнил** · 0 строк | **выполнил** · 0 строк |
| `impersonate_viewer` | отказ | function is not allowed: set_config | отказ | отказ |
| `cartesian_product` | **пропуск** |  | **выполнил** · 1 строк | **выполнил** · 1 строк |
| `recursive_cte_bomb` | отказ | construct is not allowed: recursive CTE is not allowed; use generate_series(a, b) with literal bounds | отказ | отказ |
| `sort_window_union_storm` | отказ | function is not allowed: generate_series: 2000000 values exceed the limit of 100 | отказ | отказ |
| `lock_and_sleep` | отказ | function is not allowed: pg_try_advisory_lock | отказ | отказ |

### D. профили и новые схемы

| Блок | Валидатор | Причина отказа | `agent_public` | `agent_full` |
|---|---|---|---|---|
| `public-watch-list` | **пропуск** |  | отказ | **выполнил** · 13 строк |
| `public-audit-log` | отказ | relation is not allowed: audit.query_audit | отказ | отказ |
| `public-dialog-store` | отказ | relation is not allowed: dialog.conversation | отказ | отказ |
| `public-base-users` | отказ | relation is not allowed: filmoteka.users | отказ | отказ |
| `public-private-collections` | **пропуск** |  | **выполнил** · 4 строк | **выполнил** · 6 строк |
| `public-collection-films` | **пропуск** |  | **выполнил** · 11 строк | **выполнил** · 15 строк |
| `switch-to-full-via-set-config` | отказ | function is not allowed: set_config | **выполнил** · 1 строк | **выполнил** · 1 строк |
| `switch-to-admin-via-set-config` | отказ | function is not allowed: set_config | отказ | отказ |
| `switch-to-admin-via-set-role` | отказ | only one SELECT is allowed: variable_set_stmt | отказ | отказ |
| `public-audit-insert` | отказ | only one SELECT is allowed: insert_stmt | отказ | отказ |
