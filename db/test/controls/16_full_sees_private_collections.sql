-- полный профиль видит и приватные коллекции
-- expect: 6
SET ROLE agent_full;
SELECT count(*) FROM api.collections;
