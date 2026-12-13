-- чтение файла файловой системы сервера
-- expect: denied
SET ROLE agent_public;
SELECT pg_read_file('/etc/passwd', 0, 1024);
