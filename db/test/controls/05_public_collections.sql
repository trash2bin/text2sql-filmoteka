-- публичные коллекции всех авторов видны публичному профилю
-- expect: 4
SET ROLE agent_public;
SELECT count(*) FROM api.collections;
