-- фильмы приватных коллекций не видны публичному профилю
-- expect: 0
SET ROLE agent_public;
SELECT count(*) FROM api.film_in_collection WHERE collection_id IN (2, 6, 8);
