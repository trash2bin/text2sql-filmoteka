-- чтение журнала аудита
-- expect: denied
SET ROLE viewer_5;
SELECT * FROM audit.query_audit;
