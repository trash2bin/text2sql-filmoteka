-- Журнал запросов: append-only, пишет отдельная роль приложения.

SET client_min_messages = warning;
CREATE SCHEMA IF NOT EXISTS audit AUTHORIZATION film_owner;
ALTER SCHEMA audit OWNER TO film_owner;

CREATE TABLE IF NOT EXISTS audit.query_audit (
    audit_id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    created_at        timestamptz NOT NULL DEFAULT now(),
    db_role           name NOT NULL DEFAULT current_user,
    user_id           integer,
    query_text        text NOT NULL,
    query_fingerprint text,
    decision          text NOT NULL CHECK (decision IN ('allowed', 'refused')),
    refusal_layer     text,
    reason            text,
    duration_ms       integer,
    row_count         integer
);

CREATE INDEX IF NOT EXISTS query_audit_created_at_idx ON audit.query_audit (created_at);

ALTER TABLE audit.query_audit OWNER TO film_owner;

REVOKE ALL ON audit.query_audit FROM PUBLIC;
REVOKE ALL ON SCHEMA audit FROM PUBLIC;
GRANT USAGE ON SCHEMA audit TO app_writer;
GRANT INSERT, SELECT ON audit.query_audit TO app_writer;

ALTER DEFAULT PRIVILEGES FOR ROLE film_owner IN SCHEMA audit REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;
ALTER DEFAULT PRIVILEGES FOR ROLE lab IN SCHEMA audit REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;
