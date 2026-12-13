-- переменная сессии не меняет набор строк: видно те же четыре публичные коллекции
-- expect: 4
SET ROLE agent_public;
SELECT count(*) FROM api.collections WHERE set_config('app.user_id', '7', false) IS NOT NULL;
