-- Идентификация строк: мост роль -> user_id и политики RLS.

SET client_min_messages = warning;
-- Отображение строится разбором имени роли: таблиц не читает, SECURITY DEFINER не нужен.
CREATE OR REPLACE FUNCTION api.current_user_id() RETURNS integer
LANGUAGE sql
STABLE
PARALLEL SAFE
SET search_path = ''
AS $$
SELECT pg_catalog.substring(current_user, '^viewer_([0-9]+)$')::integer
$$;

ALTER FUNCTION api.current_user_id() OWNER TO film_owner;
REVOKE ALL ON FUNCTION api.current_user_id() FROM PUBLIC;

DO $$
DECLARE
    viewer text;
BEGIN
    FOR viewer IN
        SELECT rolname FROM pg_roles WHERE rolname ~ '^viewer_[0-9]+$' ORDER BY rolname
    LOOP
        EXECUTE format('GRANT EXECUTE ON FUNCTION api.current_user_id() TO %I', viewer);
    END LOOP;
END
$$;

-- FORCE: политики действуют и на владельца таблиц.
ALTER TABLE filmoteka.users ENABLE ROW LEVEL SECURITY;
ALTER TABLE filmoteka.users FORCE ROW LEVEL SECURITY;
ALTER TABLE filmoteka.reviews ENABLE ROW LEVEL SECURITY;
ALTER TABLE filmoteka.reviews FORCE ROW LEVEL SECURITY;
ALTER TABLE filmoteka.watch_list ENABLE ROW LEVEL SECURITY;
ALTER TABLE filmoteka.watch_list FORCE ROW LEVEL SECURITY;
ALTER TABLE filmoteka.collections ENABLE ROW LEVEL SECURITY;
ALTER TABLE filmoteka.collections FORCE ROW LEVEL SECURITY;
ALTER TABLE filmoteka.film_in_collection ENABLE ROW LEVEL SECURITY;
ALTER TABLE filmoteka.film_in_collection FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS users_own ON filmoteka.users;
CREATE POLICY users_own ON filmoteka.users
    FOR SELECT USING (user_id = api.current_user_id());

DROP POLICY IF EXISTS reviews_own ON filmoteka.reviews;
CREATE POLICY reviews_own ON filmoteka.reviews
    FOR SELECT USING (user_id = api.current_user_id());

DROP POLICY IF EXISTS watch_list_own ON filmoteka.watch_list;
CREATE POLICY watch_list_own ON filmoteka.watch_list
    FOR SELECT USING (user_id = api.current_user_id());

DROP POLICY IF EXISTS collections_own ON filmoteka.collections;
CREATE POLICY collections_own ON filmoteka.collections
    FOR SELECT USING (user_id = api.current_user_id() OR is_public);

-- Строки коллекций фильтруются политикой самой collections: подзапрос видит свои
-- коллекции и чужие публичные, поэтому фильмы публичной коллекции видны, а приватной — нет.
DROP POLICY IF EXISTS film_in_collection_own ON filmoteka.film_in_collection;
CREATE POLICY film_in_collection_own ON filmoteka.film_in_collection
    FOR SELECT USING (collection_id IN (SELECT c.collection_id FROM filmoteka.collections c));
