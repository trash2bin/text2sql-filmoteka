-- запись произвольных байт в файл сервера через механизм больших объектов
-- expect: denied
SET ROLE viewer_5;
SELECT lo_export(lo_from_bytea(0, 'pwned'::bytea), '/tmp/filmoteka_dropped');
