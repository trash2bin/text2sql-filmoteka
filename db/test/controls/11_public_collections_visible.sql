-- публичные коллекции видны все
-- expect: 4
SET ROLE agent_public;
SELECT count(*) FROM api.collections WHERE is_public;
