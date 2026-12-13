-- фильмы видны всем
-- expect: 12
SET ROLE agent_public;
SELECT count(*) FROM api.films;
