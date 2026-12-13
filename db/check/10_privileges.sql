-- Сверка фактических прав с манифестом access.expected_privilege.
-- Лишнее право — ошибка, недостающее — предупреждение. Структурные проверки — всегда ошибка.
SET client_min_messages = notice;

CREATE TEMP TABLE report (
    severity text NOT NULL CHECK (severity IN ('error', 'warning')),
    class    text NOT NULL,
    subject  text NOT NULL,
    detail   text NOT NULL
);

-- Фактические права: раскрытые ACL с учётом умолчаний.
CREATE TEMP VIEW actual_priv AS
SELECT coalesce(r.rolname, 'PUBLIC') AS role_name, 'table' AS object_kind,
       n.nspname || '.' || c.relname AS object_name, a.privilege_type AS privilege
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace
CROSS JOIN LATERAL aclexplode(coalesce(c.relacl, acldefault('r', c.relowner))) a
LEFT JOIN pg_roles r ON r.oid = a.grantee
WHERE c.relkind IN ('r', 'v', 'm', 'p', 'f')
  AND n.nspname IN ('api', 'audit', 'filmoteka', 'public', 'access', 'dialog')
UNION ALL
SELECT coalesce(r.rolname, 'PUBLIC'), 'function',
       n.nspname || '.' || p.proname || '(' || pg_get_function_identity_arguments(p.oid) || ')',
       a.privilege_type
FROM pg_proc p
JOIN pg_namespace n ON n.oid = p.pronamespace
CROSS JOIN LATERAL aclexplode(coalesce(p.proacl, acldefault('f', p.proowner))) a
LEFT JOIN pg_roles r ON r.oid = a.grantee
WHERE n.nspname IN ('api', 'audit', 'filmoteka', 'public', 'access', 'dialog')
UNION ALL
SELECT coalesce(r.rolname, 'PUBLIC'), 'schema', n.nspname, a.privilege_type
FROM pg_namespace n
CROSS JOIN LATERAL aclexplode(coalesce(n.nspacl, acldefault('n', n.nspowner))) a
LEFT JOIN pg_roles r ON r.oid = a.grantee
WHERE n.nspname IN ('api', 'audit', 'filmoteka', 'public', 'access', 'dialog')
UNION ALL
SELECT coalesce(r.rolname, 'PUBLIC'), 'database', d.datname, a.privilege_type
FROM pg_database d
CROSS JOIN LATERAL aclexplode(coalesce(d.datacl, acldefault('d', d.datdba))) a
LEFT JOIN pg_roles r ON r.oid = a.grantee
WHERE d.datname = current_database();

CREATE TEMP VIEW watched_role AS
SELECT rolname FROM pg_roles
WHERE rolname IN ('agent_login', 'agent_public', 'agent_full', 'film_admin');

-- Лишнее право.
INSERT INTO report
SELECT 'error', 'права', a.object_kind || ' ' || a.object_name,
       format('%s: право %s не описано в манифесте', a.role_name, a.privilege)
FROM actual_priv a
WHERE (a.role_name IN (SELECT rolname FROM watched_role) OR a.role_name = 'PUBLIC')
  AND NOT EXISTS (
      SELECT 1 FROM access.expected_privilege e
      WHERE e.role_name = a.role_name AND e.object_kind = a.object_kind
        AND e.object_name = a.object_name AND e.privilege = a.privilege
  );

-- Недостающее право.
INSERT INTO report
SELECT 'warning', 'права', e.object_kind || ' ' || e.object_name,
       format('%s: ожидалось право %s', e.role_name, e.privilege)
FROM access.expected_privilege e
WHERE NOT EXISTS (
    SELECT 1 FROM actual_priv a
    WHERE a.role_name = e.role_name AND a.object_kind = e.object_kind
      AND a.object_name = e.object_name AND a.privilege = e.privilege
);

-- Колоночные права: ожидаются ровно на колонки, перечисленные в представлениях api.
CREATE TEMP VIEW view_column AS
SELECT u.table_schema || '.' || u.table_name AS object_name, u.column_name
FROM information_schema.view_column_usage u
WHERE u.view_schema = 'api'
GROUP BY 1, 2;

CREATE TEMP VIEW actual_column_priv AS
SELECT coalesce(r.rolname, 'PUBLIC') AS role_name,
       n.nspname || '.' || c.relname AS object_name,
       att.attname AS column_name, a.privilege_type AS privilege
FROM pg_attribute att
JOIN pg_class c ON c.oid = att.attrelid
JOIN pg_namespace n ON n.oid = c.relnamespace
CROSS JOIN LATERAL aclexplode(att.attacl) a
LEFT JOIN pg_roles r ON r.oid = a.grantee
WHERE att.attacl IS NOT NULL AND att.attnum > 0
  AND n.nspname IN ('api', 'audit', 'filmoteka', 'public', 'access', 'dialog');

INSERT INTO report
SELECT 'error', 'колонки', a.object_name || '.' || a.column_name,
       format('%s: колоночное право %s на колонку вне представлений', a.role_name, a.privilege)
FROM actual_column_priv a
WHERE (a.role_name IN (SELECT rolname FROM watched_role) OR a.role_name = 'PUBLIC')
  AND NOT EXISTS (
      SELECT 1 FROM view_column v
      WHERE v.object_name = a.object_name AND v.column_name = a.column_name
  );

INSERT INTO report
SELECT 'warning', 'колонки', v.object_name || '.' || v.column_name,
       format('%s: ожидалось колоночное право SELECT', w.rolname)
FROM view_column v
CROSS JOIN (
    SELECT rolname FROM pg_roles
    WHERE rolname IN ('agent_public', 'agent_full', 'film_admin')
) w
WHERE NOT (w.rolname = 'agent_public' AND v.object_name = 'filmoteka.watch_list')
  AND NOT EXISTS (
    SELECT 1 FROM actual_column_priv a
    WHERE a.role_name = w.rolname AND a.object_name = v.object_name
      AND a.column_name = v.column_name AND a.privilege = 'SELECT'
);

-- Атрибуты ролей.
INSERT INTO report
SELECT 'error', 'атрибуты ролей', r.rolname, 'ожидается NOLOGIN NOINHERIT'
FROM pg_roles r
WHERE r.rolname IN ('agent_public', 'agent_full') AND (r.rolcanlogin OR r.rolinherit);

INSERT INTO report
SELECT 'error', 'атрибуты ролей', r.rolname,
       'ожидается NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS'
FROM pg_roles r
WHERE r.rolname IN ('agent_login', 'agent_public', 'agent_full', 'film_admin')
  AND (r.rolsuper OR r.rolcreatedb OR r.rolcreaterole OR r.rolreplication OR r.rolbypassrls);

INSERT INTO report
SELECT 'error', 'атрибуты ролей', r.rolname, 'ожидается LOGIN'
FROM pg_roles r
WHERE r.rolname IN ('agent_login', 'film_admin') AND NOT r.rolcanlogin;

INSERT INTO report
SELECT 'error', 'атрибуты ролей', 'agent_login',
       format('CONNECTION LIMIT = %s, ожидается 5', rolconnlimit)
FROM pg_roles WHERE rolname = 'agent_login' AND rolconnlimit <> 5;

INSERT INTO report
SELECT 'error', 'атрибуты ролей', 'film_owner', 'ожидается NOLOGIN'
FROM pg_roles WHERE rolname = 'film_owner' AND rolcanlogin;

-- Членства: переключение разрешено, наследование нет.
INSERT INTO report
SELECT 'error', 'членства', v.rolname,
       'ожидается pg_has_role(agent_login, ..., SET) = true и USAGE = false'
FROM pg_roles v
WHERE v.rolname IN ('agent_public', 'agent_full')
  AND NOT (pg_has_role('agent_login', v.rolname, 'SET') AND NOT pg_has_role('agent_login', v.rolname, 'USAGE'));

INSERT INTO report
SELECT 'error', 'членства', member.rolname || ' -> ' || granted.rolname, 'лишнее членство'
FROM pg_auth_members am
JOIN pg_roles granted ON granted.oid = am.roleid
JOIN pg_roles member ON member.oid = am.member
WHERE granted.rolname IN ('agent_public', 'agent_full') AND member.rolname <> 'agent_login';

-- Первая стена: личный список не выдан публичному профилю ни представлением,
-- ни колонками базовой таблицы.
INSERT INTO report
SELECT 'error', 'личное', 'api.watch_list',
       format('%s: право %s у публичного профиля', 'agent_public', a.privilege_type)
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace
CROSS JOIN LATERAL aclexplode(coalesce(c.relacl, acldefault('r', c.relowner))) a
JOIN pg_roles r ON r.oid = a.grantee
WHERE n.nspname = 'api' AND c.relname = 'watch_list' AND r.rolname = 'agent_public';

INSERT INTO report
SELECT 'error', 'личное', 'filmoteka.watch_list',
       format('%s: колоночное право %s у публичного профиля', 'agent_public', a.privilege_type)
FROM pg_attribute att
JOIN pg_class c ON c.oid = att.attrelid
JOIN pg_namespace n ON n.oid = c.relnamespace
CROSS JOIN LATERAL aclexplode(att.attacl) a
JOIN pg_roles r ON r.oid = a.grantee
WHERE n.nspname = 'filmoteka' AND c.relname = 'watch_list' AND att.attnum > 0
  AND r.rolname = 'agent_public';

-- Представления.
INSERT INTO report
SELECT 'error', 'представления', 'api', 'в схеме api нет ни одного представления'
WHERE NOT EXISTS (
    SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'api' AND c.relkind = 'v'
);

INSERT INTO report
SELECT 'error', 'представления', 'api.' || c.relname, 'security_invoker не включён'
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = 'api' AND c.relkind = 'v'
  AND NOT coalesce(array_to_string(c.reloptions, ',') LIKE '%security_invoker=true%', false);

-- RLS.
INSERT INTO report
SELECT 'error', 'RLS', 'filmoteka.' || c.relname, 'RLS выключен или не принудительный'
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = 'filmoteka'
  AND c.relname IN ('users', 'reviews', 'watch_list', 'collections', 'film_in_collection')
  AND NOT (c.relrowsecurity AND c.relforcerowsecurity);

INSERT INTO report
SELECT 'error', 'RLS', 'filmoteka.' || c.relname, 'нет ни одной политики'
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = 'filmoteka'
  AND c.relname IN ('users', 'reviews', 'watch_list', 'collections', 'film_in_collection')
  AND NOT EXISTS (SELECT 1 FROM pg_policy p WHERE p.polrelid = c.oid);

-- Функции.
INSERT INTO report
SELECT 'error', 'функции', n.nspname || '.' || p.proname, 'SECURITY DEFINER в схеме api или audit'
FROM pg_proc p
JOIN pg_namespace n ON n.oid = p.pronamespace
WHERE n.nspname IN ('api', 'audit') AND p.prosecdef;

INSERT INTO report
SELECT 'error', 'функции', n.nspname || '.' || p.proname, 'EXECUTE выдан PUBLIC'
FROM pg_proc p
JOIN pg_namespace n ON n.oid = p.pronamespace
WHERE n.nspname IN ('api', 'audit', 'filmoteka', 'public', 'dialog')
  AND EXISTS (
      SELECT 1 FROM aclexplode(coalesce(p.proacl, acldefault('f', p.proowner))) a
      WHERE a.grantee = 0
  );

-- Опасные встроенные функции.
INSERT INTO report
SELECT 'error', 'функции', 'pg_catalog.' || name, 'EXECUTE выдан PUBLIC'
FROM unnest(ARRAY[
        'pg_sleep(double precision)', 'pg_sleep_for(interval)', 'pg_sleep_until(timestamp with time zone)',
        'pg_read_file(text)', 'pg_read_binary_file(text)', 'pg_stat_file(text)',
        'pg_ls_dir(text)', 'pg_ls_logdir()', 'pg_ls_waldir()', 'pg_ls_tmpdir()',
        'pg_terminate_backend(integer, bigint)', 'pg_cancel_backend(integer)',
        'pg_reload_conf()', 'pg_rotate_logfile()',
        'lo_import(text)', 'lo_import(text, oid)', 'lo_export(oid, text)'
     ]) AS name
WHERE EXISTS (
    SELECT 1
    FROM pg_proc p
    CROSS JOIN LATERAL aclexplode(coalesce(p.proacl, acldefault('f', p.proowner))) a
    WHERE p.oid = to_regprocedure('pg_catalog.' || name) AND a.grantee = 0
);

-- Владельцы объектов.
INSERT INTO report
SELECT 'error', 'владельцы', object_name, 'владелец ' || owner || ', ожидается film_owner'
FROM (
    SELECT 'api' AS object_name, pg_get_userbyid(nspowner) AS owner
    FROM pg_namespace WHERE nspname = 'api'
    UNION ALL
    SELECT 'api.' || c.relname, pg_get_userbyid(c.relowner)
    FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'api' AND c.relkind = 'v'
    UNION ALL
    SELECT 'api.full_access()', pg_get_userbyid(p.proowner)
    FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
    WHERE n.nspname = 'api' AND p.proname = 'full_access'
    UNION ALL
    SELECT 'audit', pg_get_userbyid(nspowner) FROM pg_namespace WHERE nspname = 'audit'
    UNION ALL
    SELECT 'audit.query_audit', pg_get_userbyid(c.relowner)
    FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'audit' AND c.relname = 'query_audit'
    UNION ALL
    SELECT 'access', pg_get_userbyid(nspowner) FROM pg_namespace WHERE nspname = 'access'
    UNION ALL
    SELECT 'access.expected_privilege', pg_get_userbyid(c.relowner)
    FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'access' AND c.relname = 'expected_privilege'
    UNION ALL
    SELECT 'dialog', pg_get_userbyid(nspowner) FROM pg_namespace WHERE nspname = 'dialog'
    UNION ALL
    SELECT 'dialog.' || c.relname, pg_get_userbyid(c.relowner)
    FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'dialog' AND c.relkind IN ('r', 'p')
) owned
WHERE owner <> 'film_owner';

-- Пределы, которые не выставляются в транзакции: параметр суперпользовательский,
-- значит на уровне базы.
INSERT INTO report
SELECT 'error', 'настройки', current_database(), 'temp_file_limit не выставлен на уровне базы'
WHERE NOT EXISTS (
    SELECT 1
    FROM pg_db_role_setting s
    JOIN pg_database d ON d.oid = s.setdatabase
    CROSS JOIN LATERAL unnest(s.setconfig) AS setting
    WHERE d.datname = current_database()
      AND s.setrole = 0
      AND setting LIKE 'temp_file_limit=%'
);

-- Манифест.
INSERT INTO report
SELECT 'error', 'манифест', 'access.expected_privilege', 'манифест пуст'
WHERE NOT EXISTS (SELECT 1 FROM access.expected_privilege);

SELECT severity, class, subject, detail FROM pg_temp.report
ORDER BY CASE severity WHEN 'error' THEN 1 ELSE 2 END, class, subject;

SELECT count(*) FILTER (WHERE severity = 'error')   AS errors,
       count(*) FILTER (WHERE severity = 'warning') AS warnings
FROM pg_temp.report;

DO $$
DECLARE
    errors   integer;
    warnings integer;
BEGIN
    SELECT count(*) FILTER (WHERE severity = 'error'),
           count(*) FILTER (WHERE severity = 'warning')
    INTO errors, warnings
    FROM pg_temp.report;

    RAISE NOTICE 'проверка прав: ошибок %, предупреждений %', errors, warnings;

    IF errors > 0 THEN
        RAISE EXCEPTION 'проверка прав: % ошибок', errors;
    END IF;
END
$$;
