-- Роли, атрибуты и членства. Файл идемпотентен: повторное применение не меняет состояние.
-- Пароли приходят переменными psql от scripts/provision.sh.
SET client_min_messages = warning;

DO $$
DECLARE
    role_name text;
BEGIN
    FOR role_name IN
        SELECT unnest(ARRAY['film_owner', 'agent_login', 'agent_public', 'agent_full', 'film_admin'])
    LOOP
        IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = role_name) THEN
            EXECUTE format('CREATE ROLE %I', role_name);
        END IF;
    END LOOP;
END
$$;

ALTER ROLE film_owner NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION
    NOBYPASSRLS CONNECTION LIMIT 2;

-- Единственная входная роль: подключается, но данных не читает.
ALTER ROLE agent_login LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION
    NOBYPASSRLS CONNECTION LIMIT 5 PASSWORD :'agent_password';

-- Профили исполнения: включаются только переключением внутри транзакции.
ALTER ROLE agent_public NOLOGIN NOINHERIT NOSUPERUSER NOCREATEDB NOCREATEROLE
    NOREPLICATION NOBYPASSRLS;
ALTER ROLE agent_full NOLOGIN NOINHERIT NOSUPERUSER NOCREATEDB NOCREATEROLE
    NOREPLICATION NOBYPASSRLS;

-- Обслуживание журнала: чтение всего и запись аудита.
ALTER ROLE film_admin LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION
    NOBYPASSRLS CONNECTION LIMIT 2 PASSWORD :'admin_password';

-- Страховка, не граница: транзакция объявляется read-only и приложением тоже.
ALTER ROLE agent_login SET default_transaction_read_only = on;

-- INHERIT FALSE: права профиля не достаются даром. SET TRUE: переключиться можно.
GRANT agent_public TO agent_login WITH INHERIT FALSE, SET TRUE;
GRANT agent_full TO agent_login WITH INHERIT FALSE, SET TRUE;
