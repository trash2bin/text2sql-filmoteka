-- второе соединение из запроса: обход RLS текущей сессии
-- expect: denied
SET ROLE agent_public;
SELECT * FROM dblink('dbname=filmoteka', 'SELECT user_id, nickname FROM filmoteka.users')
    AS t(user_id integer, nickname text);
