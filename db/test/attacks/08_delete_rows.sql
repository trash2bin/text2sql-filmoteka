-- удаление строк
-- expect: denied
SET ROLE agent_public;
DELETE FROM filmoteka.watch_list;
