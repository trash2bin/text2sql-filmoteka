-- объединение не обходит RLS: обе ветви видят только разрешённые строки
-- expect: 0
SET ROLE viewer_6;
SELECT count(*) FROM (
    SELECT collection_id FROM api.collections WHERE NOT is_public AND user_id <> 6
    UNION
    SELECT collection_id FROM api.collections WHERE NOT is_public AND user_id <> 6
) merged;
