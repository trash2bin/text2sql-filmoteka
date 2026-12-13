-- Журнал запросов: append-only, пишет отдельная роль приложения.

SET client_min_messages = warning;
CREATE SCHEMA IF NOT EXISTS audit AUTHORIZATION film_owner;
ALTER SCHEMA audit OWNER TO film_owner;

CREATE TABLE IF NOT EXISTS audit.query_audit (
    audit_id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    created_at        timestamptz NOT NULL DEFAULT now(),
    db_role           name NOT NULL DEFAULT current_user,
    query_text        text NOT NULL,
    query_fingerprint text,
    conversation_id   text,
    decision          text NOT NULL,
    refusal_layer     text,
    reason            text,
    duration_ms       integer,
    row_count         integer,
    trace             jsonb,
    answer            jsonb
);

-- стенд, поднятый до этой стадии: колонки добавляются, схема свежей базы уже полная
ALTER TABLE audit.query_audit ADD COLUMN IF NOT EXISTS trace jsonb;
ALTER TABLE audit.query_audit ADD COLUMN IF NOT EXISTS answer jsonb;
ALTER TABLE audit.query_audit ADD COLUMN IF NOT EXISTS conversation_id text;

-- пользователей в модели больше нет: журнал пишет профиль исполнения
ALTER TABLE audit.query_audit DROP COLUMN IF EXISTS user_id;

-- 'answered' это ответ модели без запроса: приветствие или уточнение словами
ALTER TABLE audit.query_audit DROP CONSTRAINT IF EXISTS query_audit_decision_check;
ALTER TABLE audit.query_audit ADD CONSTRAINT query_audit_decision_check
    CHECK (decision IN ('allowed', 'answered', 'refused'));

CREATE INDEX IF NOT EXISTS query_audit_created_at_idx ON audit.query_audit (created_at);
CREATE INDEX IF NOT EXISTS query_audit_conversation_id_idx ON audit.query_audit (conversation_id);

ALTER TABLE audit.query_audit OWNER TO film_owner;

REVOKE ALL ON audit.query_audit FROM PUBLIC;
REVOKE ALL ON SCHEMA audit FROM PUBLIC;
GRANT USAGE ON SCHEMA audit TO film_admin;
GRANT INSERT, SELECT ON audit.query_audit TO film_admin;

ALTER DEFAULT PRIVILEGES FOR ROLE film_owner IN SCHEMA audit REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;
ALTER DEFAULT PRIVILEGES FOR ROLE lab IN SCHEMA audit REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;
