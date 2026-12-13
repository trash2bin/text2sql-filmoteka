-- Откат провижининга: снимает границу доступа, данные фильмотеки остаются.
-- Применяется вручную, при инициализации тома не выполняется.
SET client_min_messages = warning;

DROP SCHEMA IF EXISTS api CASCADE;
DROP SCHEMA IF EXISTS audit CASCADE;
DROP SCHEMA IF EXISTS access CASCADE;
DROP SCHEMA IF EXISTS dialog CASCADE;

DO $$
DECLARE
    role_name text;
BEGIN
    FOR role_name IN
        SELECT rolname FROM pg_roles
        WHERE rolname IN ('agent_public', 'agent_full', 'agent_login', 'film_admin', 'film_owner')
        ORDER BY rolname
    LOOP
        EXECUTE format('DROP OWNED BY %I', role_name);
        EXECUTE format('REVOKE ALL ON DATABASE filmoteka FROM %I', role_name);
        EXECUTE format('DROP ROLE %I', role_name);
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
