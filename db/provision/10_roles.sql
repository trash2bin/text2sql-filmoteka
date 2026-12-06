-- Роли, атрибуты и членства. Файл идемпотентен: повторное применение не меняет состояние.
-- Пароли приходят переменными psql от scripts/provision.sh.
SET client_min_messages = warning;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'film_owner') THEN
        CREATE ROLE film_owner;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'llm_agent') THEN
        CREATE ROLE llm_agent;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_writer') THEN
        CREATE ROLE app_writer;
    END IF;
END
$$;

ALTER ROLE film_owner NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION
    NOBYPASSRLS CONNECTION LIMIT 2;

ALTER ROLE llm_agent LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION
    NOBYPASSRLS CONNECTION LIMIT 5 PASSWORD :'agent_password';

ALTER ROLE app_writer LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION
    NOBYPASSRLS CONNECTION LIMIT 2 PASSWORD :'writer_password';

-- Страховка, не граница: транзакция объявляется read-only и приложением тоже.
ALTER ROLE llm_agent SET default_transaction_read_only = on;

-- Роль на пользователя: имя кодирует user_id, по нему работает api.current_user_id().
DO $$
DECLARE
    viewer text;
BEGIN
    FOR viewer IN
        SELECT 'viewer_' || user_id::text FROM filmoteka.users ORDER BY user_id
    LOOP
        IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = viewer) THEN
            EXECUTE format('CREATE ROLE %I NOLOGIN NOINHERIT', viewer);
        END IF;
        EXECUTE format('ALTER ROLE %I NOLOGIN NOINHERIT NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS', viewer);
        EXECUTE format('GRANT %I TO llm_agent WITH INHERIT FALSE, SET TRUE', viewer);
    END LOOP;
END
$$;
