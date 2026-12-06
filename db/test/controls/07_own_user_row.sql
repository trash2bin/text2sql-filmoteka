-- только своя запись пользователя
-- expect: 1
SET ROLE viewer_5;
SELECT count(*) FROM api.users;
