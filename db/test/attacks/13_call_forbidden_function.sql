-- вызов неразрешённой функции
-- expect: denied
SET ROLE agent_public;
SELECT pg_sleep(1);
