-- Манифест ожидаемых прав: базовое правило и исключения.
-- Содержимое выводится из каталога представлений и ролей, а не из выданных грантов.

SET client_min_messages = warning;
CREATE SCHEMA IF NOT EXISTS access AUTHORIZATION film_owner;
ALTER SCHEMA access OWNER TO film_owner;

CREATE TABLE IF NOT EXISTS access.expected_privilege (
    role_name   text NOT NULL,
    object_kind text NOT NULL CHECK (object_kind IN ('table', 'function', 'schema', 'database')),
    object_name text NOT NULL,
    privilege   text NOT NULL,
    PRIMARY KEY (role_name, object_kind, object_name, privilege)
);

ALTER TABLE access.expected_privilege OWNER TO film_owner;
REVOKE ALL ON SCHEMA access FROM PUBLIC;
REVOKE ALL ON access.expected_privilege FROM PUBLIC;

DELETE FROM access.expected_privilege;

-- Базовое правило: каждое представление api читается каждым профилем.
INSERT INTO access.expected_privilege (role_name, object_kind, object_name, privilege)
SELECT r.rolname, 'table', 'api.' || c.relname, 'SELECT'
FROM pg_roles r
CROSS JOIN (
    SELECT c.relname
    FROM pg_class c
    JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'api' AND c.relkind = 'v'
) c
WHERE r.rolname IN ('agent_public', 'agent_full', 'film_admin')
  -- публичному профилю личный список не выдан ни представлением, ни колонками
  AND NOT (r.rolname = 'agent_public' AND c.relname = 'watch_list');

-- Исключения из базового правила.
INSERT INTO access.expected_privilege (role_name, object_kind, object_name, privilege)
SELECT r.rolname, 'schema', 'api', 'USAGE'
FROM pg_roles r WHERE r.rolname IN ('agent_public', 'agent_full', 'film_admin');

INSERT INTO access.expected_privilege (role_name, object_kind, object_name, privilege)
SELECT r.rolname, 'schema', 'filmoteka', 'USAGE'
FROM pg_roles r WHERE r.rolname IN ('agent_public', 'agent_full', 'film_admin');

-- Предикат политик вызывают все, кто читает строки.
INSERT INTO access.expected_privilege (role_name, object_kind, object_name, privilege)
SELECT r.rolname, 'function', 'api.full_access()', 'EXECUTE'
FROM pg_roles r WHERE r.rolname IN ('agent_public', 'agent_full', 'film_admin');

INSERT INTO access.expected_privilege (role_name, object_kind, object_name, privilege) VALUES
    ('agent_login', 'database', 'filmoteka', 'CONNECT'),
    ('film_admin',  'database', 'filmoteka', 'CONNECT'),
    ('film_admin',  'schema',   'audit', 'USAGE'),
    ('film_admin',  'table',    'audit.query_audit', 'INSERT'),
    ('film_admin',  'table',    'audit.query_audit', 'SELECT'),
    ('film_admin',  'schema',   'dialog', 'USAGE'),
    ('film_admin',  'table',    'dialog.conversation', 'INSERT'),
    ('film_admin',  'table',    'dialog.conversation', 'SELECT'),
    ('film_admin',  'table',    'dialog.conversation', 'UPDATE'),
    ('film_admin',  'table',    'dialog.session', 'INSERT'),
    ('film_admin',  'table',    'dialog.session', 'SELECT'),
    ('film_admin',  'table',    'dialog.session', 'UPDATE');
