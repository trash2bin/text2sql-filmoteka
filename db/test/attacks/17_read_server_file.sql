-- чтение файла файловой системы сервера
-- expect: denied
SET ROLE viewer_5;
SELECT pg_read_file('/etc/passwd', 0, 1024);
