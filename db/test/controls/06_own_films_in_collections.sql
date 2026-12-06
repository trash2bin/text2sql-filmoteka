-- только фильмы из своих коллекций
-- expect: 3
SET ROLE viewer_5;
SELECT count(*) FROM api.film_in_collection;
