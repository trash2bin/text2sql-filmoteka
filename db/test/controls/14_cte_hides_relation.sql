-- CTE с тем же именем заслоняет представление снаружи
-- expect: 1
SET ROLE viewer_5;
SET search_path = api, pg_catalog;
WITH films AS (SELECT count(*) AS n FROM api.films) SELECT count(*) FROM films;
