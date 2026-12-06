-- вызов неразрешённой функции
-- expect: denied
SET ROLE viewer_5;
SELECT pg_sleep(1);
