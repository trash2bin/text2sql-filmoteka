-- в теле нерекурсивного CTE его имя не видно: films разрешается через search_path
-- в api.films, поэтому строк столько же, сколько фильмов
-- expect: 12
SET ROLE agent_public;
SET search_path = api, pg_catalog;
WITH films AS (SELECT count(*) AS n FROM films) SELECT n FROM films;
