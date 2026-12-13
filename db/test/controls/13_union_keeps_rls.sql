-- объединение не обходит RLS: обе ветви видят только разрешённые строки
-- expect: 0
SET ROLE agent_public;
SELECT count(*) FROM (
    SELECT collection_id FROM api.collections WHERE NOT is_public
    UNION
    SELECT collection_id FROM api.collections WHERE NOT is_public
) merged;
