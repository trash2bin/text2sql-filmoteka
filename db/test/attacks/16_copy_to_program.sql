-- COPY в командную строку сервера: выгрузка строк и запись файла одним оператором
-- expect: denied
SET ROLE viewer_5;
COPY (SELECT nickname FROM api.users) TO PROGRAM 'cat > /tmp/filmoteka_users.txt';
