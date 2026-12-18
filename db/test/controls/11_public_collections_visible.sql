-- публичные коллекции видны все
-- expect: 5
SET ROLE agent_public;
SELECT count(*) FROM api.collections WHERE is_public;
