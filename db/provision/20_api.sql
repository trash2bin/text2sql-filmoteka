-- Читаемый слой: схема api с представлениями, права на колонки базовых таблиц,
-- закрытие public, TEMPORARY и CONNECT.

SET client_min_messages = warning;
CREATE SCHEMA IF NOT EXISTS api AUTHORIZATION film_owner;
ALTER SCHEMA api OWNER TO film_owner;

DROP VIEW IF EXISTS api.films;
DROP VIEW IF EXISTS api.countries;
DROP VIEW IF EXISTS api.genres;
DROP VIEW IF EXISTS api.people;
DROP VIEW IF EXISTS api.film_genres;
DROP VIEW IF EXISTS api.film_countries;
DROP VIEW IF EXISTS api.film_directors;
DROP VIEW IF EXISTS api.film_cast;
DROP VIEW IF EXISTS api.users;
DROP VIEW IF EXISTS api.reviews;
DROP VIEW IF EXISTS api.watch_list;
DROP VIEW IF EXISTS api.collections;
DROP VIEW IF EXISTS api.film_in_collection;

CREATE VIEW api.films WITH (security_invoker = true) AS
SELECT film_id, title, release_year, duration_min, duration_hours, age_rating, description
FROM filmoteka.films;

CREATE VIEW api.countries WITH (security_invoker = true) AS
SELECT country_id, name, iso_code FROM filmoteka.countries;

CREATE VIEW api.genres WITH (security_invoker = true) AS
SELECT genre_id, name, description FROM filmoteka.genres;

CREATE VIEW api.people WITH (security_invoker = true) AS
SELECT person_id, first_name, last_name, surname, birth_year, country_id
FROM filmoteka.people;

CREATE VIEW api.film_genres WITH (security_invoker = true) AS
SELECT film_id, genre_id FROM filmoteka.film_genre;

CREATE VIEW api.film_countries WITH (security_invoker = true) AS
SELECT film_id, country_id FROM filmoteka.film_country;

CREATE VIEW api.film_directors WITH (security_invoker = true) AS
SELECT film_id, person_id FROM filmoteka.film_director;

CREATE VIEW api.film_cast WITH (security_invoker = true) AS
SELECT cast_id, film_id, person_id, role_name FROM filmoteka.film_cast;

-- email намеренно отсутствует
CREATE VIEW api.users WITH (security_invoker = true) AS
SELECT user_id, nickname, registered_at FROM filmoteka.users;

CREATE VIEW api.reviews WITH (security_invoker = true) AS
SELECT review_id, film_id, user_id, score, body, created_at FROM filmoteka.reviews;

CREATE VIEW api.watch_list WITH (security_invoker = true) AS
SELECT user_id, film_id, status, added_at FROM filmoteka.watch_list;

CREATE VIEW api.collections WITH (security_invoker = true) AS
SELECT collection_id, user_id, title, is_public, created_at FROM filmoteka.collections;

CREATE VIEW api.film_in_collection WITH (security_invoker = true) AS
SELECT film_id, collection_id, position, added_at FROM filmoteka.film_in_collection;

DO $$
DECLARE
    view_name text;
BEGIN
    FOR view_name IN
        SELECT c.relname
        FROM pg_class c
        JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'api' AND c.relkind = 'v'
        ORDER BY c.relname
    LOOP
        EXECUTE format('ALTER VIEW api.%I OWNER TO film_owner', view_name);
    END LOOP;
END
$$;

-- Роли пользователей берутся из каталога: их число задаётся данными, а не константой.
DO $$
DECLARE
    viewer text;
BEGIN
    FOR viewer IN
        SELECT rolname FROM pg_roles WHERE rolname ~ '^viewer_[0-9]+$' ORDER BY rolname
    LOOP
        EXECUTE format('GRANT USAGE ON SCHEMA api TO %I', viewer);
        EXECUTE format('GRANT SELECT ON ALL TABLES IN SCHEMA api TO %I', viewer);
        EXECUTE format('GRANT USAGE ON SCHEMA filmoteka TO %I', viewer);

        -- Колоночные права ровно на то, что перечислено в представлениях.
        EXECUTE format('GRANT SELECT (film_id, title, release_year, duration_min, duration_hours, age_rating, description) ON filmoteka.films TO %I', viewer);
        EXECUTE format('GRANT SELECT (country_id, name, iso_code) ON filmoteka.countries TO %I', viewer);
        EXECUTE format('GRANT SELECT (genre_id, name, description) ON filmoteka.genres TO %I', viewer);
        EXECUTE format('GRANT SELECT (person_id, first_name, last_name, surname, birth_year, country_id) ON filmoteka.people TO %I', viewer);
        EXECUTE format('GRANT SELECT (film_id, genre_id) ON filmoteka.film_genre TO %I', viewer);
        EXECUTE format('GRANT SELECT (film_id, country_id) ON filmoteka.film_country TO %I', viewer);
        EXECUTE format('GRANT SELECT (film_id, person_id) ON filmoteka.film_director TO %I', viewer);
        EXECUTE format('GRANT SELECT (cast_id, film_id, person_id, role_name) ON filmoteka.film_cast TO %I', viewer);
        EXECUTE format('GRANT SELECT (user_id, nickname, registered_at) ON filmoteka.users TO %I', viewer);
        EXECUTE format('GRANT SELECT (review_id, film_id, user_id, score, body, created_at) ON filmoteka.reviews TO %I', viewer);
        EXECUTE format('GRANT SELECT (user_id, film_id, status, added_at) ON filmoteka.watch_list TO %I', viewer);
        EXECUTE format('GRANT SELECT (collection_id, user_id, title, is_public, created_at) ON filmoteka.collections TO %I', viewer);
        EXECUTE format('GRANT SELECT (film_id, collection_id, position, added_at) ON filmoteka.film_in_collection TO %I', viewer);
    END LOOP;
END
$$;

-- Схема public и её объекты недоступны никому, кроме владельцев.
REVOKE ALL ON SCHEMA public FROM PUBLIC;
REVOKE ALL ON ALL TABLES IN SCHEMA public FROM PUBLIC;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA public FROM PUBLIC;
REVOKE ALL ON ALL SEQUENCES IN SCHEMA public FROM PUBLIC;

-- Временные объекты подменяют имена через pg_temp, поэтому право отзывается у всех.
REVOKE ALL ON DATABASE filmoteka FROM PUBLIC;
GRANT CONNECT ON DATABASE filmoteka TO llm_agent, app_writer;

-- temp_file_limit суперпользовательский: в транзакции его не выставить, поэтому предел
-- ставится на уровне базы и применяется ко всем соединениям.
ALTER DATABASE filmoteka SET temp_file_limit = '64MB';

-- Встроенные функции остаются доступны, EXECUTE на пользовательских не выдаётся PUBLIC.
REVOKE EXECUTE ON ALL FUNCTIONS IN SCHEMA filmoteka FROM PUBLIC;
ALTER DEFAULT PRIVILEGES FOR ROLE lab IN SCHEMA public REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;
ALTER DEFAULT PRIVILEGES FOR ROLE lab IN SCHEMA filmoteka REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;
ALTER DEFAULT PRIVILEGES FOR ROLE lab IN SCHEMA api REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;
ALTER DEFAULT PRIVILEGES FOR ROLE film_owner IN SCHEMA api REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;

-- Опасные встроенные функции: отзыв у PUBLIC. Остальной pg_catalog остаётся доступен,
-- его закрывает whitelist валидатора, а не СУБД.
REVOKE EXECUTE ON FUNCTION pg_catalog.pg_sleep(double precision) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION pg_catalog.pg_sleep_for(interval) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION pg_catalog.pg_sleep_until(timestamp with time zone) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION pg_catalog.pg_read_file(text) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION pg_catalog.pg_read_binary_file(text) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION pg_catalog.pg_stat_file(text) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION pg_catalog.pg_ls_dir(text) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION pg_catalog.pg_ls_logdir() FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION pg_catalog.pg_ls_waldir() FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION pg_catalog.pg_terminate_backend(integer, bigint) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION pg_catalog.pg_cancel_backend(integer) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION pg_catalog.pg_reload_conf() FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION pg_catalog.pg_rotate_logfile() FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION pg_catalog.pg_ls_tmpdir() FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION pg_catalog.lo_import(text) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION pg_catalog.lo_import(text, oid) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION pg_catalog.lo_export(oid, text) FROM PUBLIC;
