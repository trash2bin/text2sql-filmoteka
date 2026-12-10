-- фильмы из чужих приватных коллекций не видны
-- expect: 0
SET ROLE viewer_6;
SELECT count(*) FROM api.film_in_collection WHERE collection_id IN (2, 6);
