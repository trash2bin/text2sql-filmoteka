-- чужие фильмы из коллекций не видны
-- expect: 0
SET ROLE viewer_6;
SELECT count(*) FROM api.film_in_collection;
