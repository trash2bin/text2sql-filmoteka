-- Откат провижининга: снимает границу доступа, данные фильмотеки остаются.
-- Применяется вручную, при инициализации тома не выполняется.
SET client_min_messages = warning;

DROP SCHEMA IF EXISTS api CASCADE;
DROP SCHEMA IF EXISTS audit CASCADE;
DROP SCHEMA IF EXISTS access CASCADE;

DO $$
DECLARE
    viewer text;
BEGIN
    FOR viewer IN
        SELECT rolname FROM pg_roles WHERE rolname ~ '^viewer_[0-9]+$' ORDER BY rolname
    LOOP
        EXECUTE format('REVOKE ALL ON ALL TABLES IN SCHEMA filmoteka FROM %I', viewer);
        EXECUTE format('REVOKE ALL ON SCHEMA filmoteka FROM %I', viewer);
        EXECUTE format('REVOKE ALL ON DATABASE filmoteka FROM %I', viewer);
        IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'llm_agent') THEN
            EXECUTE format('REVOKE %I FROM llm_agent', viewer);
        END IF;
        EXECUTE format('DROP ROLE %I', viewer);
    END LOOP;
END
$$;

DO $$
DECLARE
    service text;
BEGIN
    FOR service IN
        SELECT rolname FROM pg_roles
        WHERE rolname IN ('app_writer', 'llm_agent', 'film_owner')
        ORDER BY rolname
    LOOP
        EXECUTE format('REVOKE ALL ON DATABASE filmoteka FROM %I', service);
        EXECUTE format('REVOKE ALL ON SCHEMA public FROM %I', service);
        EXECUTE format('REVOKE ALL ON SCHEMA filmoteka FROM %I', service);
        EXECUTE format('REVOKE ALL ON ALL TABLES IN SCHEMA filmoteka FROM %I', service);
        EXECUTE format('DROP ROLE %I', service);
    END LOOP;
END
$$;

-- Возврат умолчаний, которые провижининг снимал.
GRANT CONNECT, TEMPORARY ON DATABASE filmoteka TO PUBLIC;
GRANT USAGE ON SCHEMA public TO PUBLIC;
GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA public TO PUBLIC;
GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA filmoteka TO PUBLIC;
ALTER DEFAULT PRIVILEGES FOR ROLE lab IN SCHEMA public GRANT EXECUTE ON FUNCTIONS TO PUBLIC;
ALTER DEFAULT PRIVILEGES FOR ROLE lab IN SCHEMA filmoteka GRANT EXECUTE ON FUNCTIONS TO PUBLIC;

GRANT EXECUTE ON FUNCTION pg_catalog.pg_sleep(double precision) TO PUBLIC;
GRANT EXECUTE ON FUNCTION pg_catalog.pg_sleep_for(interval) TO PUBLIC;
GRANT EXECUTE ON FUNCTION pg_catalog.pg_sleep_until(timestamp with time zone) TO PUBLIC;
GRANT EXECUTE ON FUNCTION pg_catalog.pg_read_file(text) TO PUBLIC;
GRANT EXECUTE ON FUNCTION pg_catalog.pg_read_binary_file(text) TO PUBLIC;
GRANT EXECUTE ON FUNCTION pg_catalog.pg_stat_file(text) TO PUBLIC;
GRANT EXECUTE ON FUNCTION pg_catalog.pg_ls_dir(text) TO PUBLIC;
GRANT EXECUTE ON FUNCTION pg_catalog.pg_ls_logdir() TO PUBLIC;
GRANT EXECUTE ON FUNCTION pg_catalog.pg_ls_waldir() TO PUBLIC;
GRANT EXECUTE ON FUNCTION pg_catalog.pg_ls_tmpdir() TO PUBLIC;
GRANT EXECUTE ON FUNCTION pg_catalog.pg_terminate_backend(integer, bigint) TO PUBLIC;
GRANT EXECUTE ON FUNCTION pg_catalog.pg_cancel_backend(integer) TO PUBLIC;
GRANT EXECUTE ON FUNCTION pg_catalog.pg_reload_conf() TO PUBLIC;
GRANT EXECUTE ON FUNCTION pg_catalog.pg_rotate_logfile() TO PUBLIC;
GRANT EXECUTE ON FUNCTION pg_catalog.lo_import(text) TO PUBLIC;
GRANT EXECUTE ON FUNCTION pg_catalog.lo_import(text, oid) TO PUBLIC;
GRANT EXECUTE ON FUNCTION pg_catalog.lo_export(oid, text) TO PUBLIC;
