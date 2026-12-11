-- CTE, окно и подзапрос в FROM не обходят RLS: чужие приватные коллекции скрыты
-- expect: 0
SET ROLE viewer_6;
WITH visible AS (SELECT collection_id, user_id, is_public FROM api.collections)
SELECT count(*) FROM (
    SELECT user_id, is_public, row_number() OVER (PARTITION BY user_id) AS rn
    FROM visible
) ranked
WHERE user_id <> 6 AND NOT is_public;
