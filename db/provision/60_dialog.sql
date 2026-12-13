-- Хранилище диалогов: история разговора и состояние сессии ядра.
-- Схема служебная: профилям исполнения она не выдана и в каталог витрины не входит.

SET client_min_messages = warning;
CREATE SCHEMA IF NOT EXISTS dialog AUTHORIZATION film_owner;
ALTER SCHEMA dialog OWNER TO film_owner;

CREATE TABLE IF NOT EXISTS dialog.conversation (
    id         text PRIMARY KEY,
    owner      text NOT NULL,
    profile    text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    history    jsonb NOT NULL DEFAULT '[]'::jsonb
);

CREATE TABLE IF NOT EXISTS dialog.session (
    id              text PRIMARY KEY,
    conversation_id text NOT NULL REFERENCES dialog.conversation (id) ON DELETE CASCADE,
    commit_seq      bigint NOT NULL DEFAULT 0,
    state           jsonb,
    updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS conversation_updated_at_idx ON dialog.conversation (updated_at);
CREATE INDEX IF NOT EXISTS session_conversation_id_idx ON dialog.session (conversation_id);

ALTER TABLE dialog.conversation OWNER TO film_owner;
ALTER TABLE dialog.session OWNER TO film_owner;

REVOKE ALL ON SCHEMA dialog FROM PUBLIC;
REVOKE ALL ON dialog.conversation FROM PUBLIC;
REVOKE ALL ON dialog.session FROM PUBLIC;

GRANT USAGE ON SCHEMA dialog TO film_admin;
GRANT SELECT, INSERT, UPDATE ON dialog.conversation TO film_admin;
GRANT SELECT, INSERT, UPDATE ON dialog.session TO film_admin;

ALTER DEFAULT PRIVILEGES FOR ROLE film_owner IN SCHEMA dialog REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;
ALTER DEFAULT PRIVILEGES FOR ROLE lab IN SCHEMA dialog REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;
