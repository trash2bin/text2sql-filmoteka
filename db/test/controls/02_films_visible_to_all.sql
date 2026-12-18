-- фильмы видны всем
-- expect: 36
SET ROLE agent_public;
SELECT count(*) FROM api.films;
