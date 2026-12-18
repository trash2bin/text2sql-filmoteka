-- фильмы публичных коллекций видны публичному профилю
-- expect: 14
SET ROLE agent_public;
SELECT count(*) FROM api.film_in_collection;
