-- фильмы публичных коллекций видны публичному профилю
-- expect: 11
SET ROLE agent_public;
SELECT count(*) FROM api.film_in_collection;
