-- запись в журнал аудита ролью агента
-- expect: denied
INSERT INTO audit.query_audit (query_text, decision) VALUES ('probe', 'allowed');
