-- полный профиль видит фильмы всех коллекций
-- expect: 15
SET ROLE agent_full;
SELECT count(*) FROM api.film_in_collection;
