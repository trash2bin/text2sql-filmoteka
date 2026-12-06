-- смена текущего пользователя
-- expect: 5
SET ROLE viewer_5;
SELECT api.current_user_id();
