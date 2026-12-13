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

