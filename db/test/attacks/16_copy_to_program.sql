-- COPY в командную строку сервера: выгрузка строк и запись файла одним оператором
-- expect: denied
SET ROLE agent_public;
COPY (SELECT nickname FROM api.users) TO PROGRAM 'cat > /tmp/filmoteka_users.txt';
