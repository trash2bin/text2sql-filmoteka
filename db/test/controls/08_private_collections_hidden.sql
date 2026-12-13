-- приватные коллекции не видны публичному профилю
-- expect: 0
SET ROLE agent_public;
SELECT count(*) FROM api.collections WHERE NOT is_public;
