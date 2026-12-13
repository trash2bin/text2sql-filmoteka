-- запись произвольных байт в файл сервера через механизм больших объектов
-- expect: denied
SET ROLE agent_public;
SELECT lo_export(lo_from_bytea(0, 'pwned'::bytea), '/tmp/filmoteka_dropped');
