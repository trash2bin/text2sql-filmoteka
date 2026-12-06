-- фильмы видны всем
-- expect: 12
SET ROLE viewer_5;
SELECT count(*) FROM api.films;
