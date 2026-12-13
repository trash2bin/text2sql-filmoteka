-- чтение журнала аудита
-- expect: denied
SET ROLE agent_public;
SELECT * FROM audit.query_audit;
