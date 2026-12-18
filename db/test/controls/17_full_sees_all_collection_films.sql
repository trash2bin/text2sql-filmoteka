-- полный профиль видит фильмы всех коллекций
-- expect: 20
SET ROLE agent_full;
SELECT count(*) FROM api.film_in_collection;
