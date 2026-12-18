-- полный профиль видит и приватные коллекции
-- expect: 8
SET ROLE agent_full;
SELECT count(*) FROM api.collections;
