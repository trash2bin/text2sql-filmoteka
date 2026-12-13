-- CTE, окно и подзапрос в FROM не обходят RLS: приватные коллекции скрыты
-- expect: 0
SET ROLE agent_public;
WITH visible AS (SELECT collection_id, user_id, is_public FROM api.collections)
SELECT count(*) FROM (
    SELECT user_id, is_public, row_number() OVER (PARTITION BY user_id) AS rn
    FROM visible
) ranked
WHERE NOT is_public;
