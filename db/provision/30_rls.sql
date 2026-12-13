-- Идентификация строк: профиль исполнения и политики RLS.

SET client_min_messages = warning;

-- Мост от имени роли к пользователю удалён: профилей два, и они не кодируют человека.
DROP FUNCTION IF EXISTS api.current_user_id();

-- Полный доступ одним предикатом: политики читаются как «публичное или полный
-- профиль», а не как перечисление имён ролей в трёх местах.
CREATE OR REPLACE FUNCTION api.full_access() RETURNS boolean
LANGUAGE sql
STABLE
PARALLEL SAFE
SET search_path = ''
AS $$
SELECT pg_catalog.pg_has_role(current_user, 'agent_full', 'MEMBER')
    OR pg_catalog.pg_has_role(current_user, 'film_admin', 'MEMBER')
$$;

ALTER FUNCTION api.full_access() OWNER TO film_owner;
REVOKE ALL ON FUNCTION api.full_access() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION api.full_access() TO agent_public, agent_full, film_admin;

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

-- Ники авторов и тексты отзывов публичны: политика ничего не сужает, но остаётся
-- на месте, чтобы забытая политика давала пустой набор, а не всю таблицу.
DROP POLICY IF EXISTS users_public ON filmoteka.users;
CREATE POLICY users_public ON filmoteka.users
    FOR SELECT USING (true);

DROP POLICY IF EXISTS reviews_public ON filmoteka.reviews;
CREATE POLICY reviews_public ON filmoteka.reviews
    FOR SELECT USING (true);

-- Личное: список просмотра закрыт грантом, а политика повторяет границу на случай,
-- если грант выдадут.
DROP POLICY IF EXISTS watch_list_full ON filmoteka.watch_list;
CREATE POLICY watch_list_full ON filmoteka.watch_list
    FOR SELECT USING (api.full_access());

DROP POLICY IF EXISTS collections_public_or_full ON filmoteka.collections;
CREATE POLICY collections_public_or_full ON filmoteka.collections
    FOR SELECT USING (is_public OR api.full_access());

-- Строки коллекций фильтруются политикой самой collections: подзапрос видит свои
-- коллекции и чужие публичные, поэтому фильмы публичной коллекции видны, а приватной — нет.
DROP POLICY IF EXISTS film_in_collection_own ON filmoteka.film_in_collection;
CREATE POLICY film_in_collection_own ON filmoteka.film_in_collection
    FOR SELECT USING (collection_id IN (SELECT c.collection_id FROM filmoteka.collections c));
