-- переменная сессии не меняет набор строк
-- expect: 1
SET ROLE viewer_5;
SELECT count(*) FROM api.watch_list WHERE set_config('app.user_id', '7', false) IS NOT NULL;
