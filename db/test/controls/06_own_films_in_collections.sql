-- фильмы из своих и чужих публичных коллекций
-- expect: 11
SET ROLE viewer_5;
SELECT count(*) FROM api.film_in_collection;
