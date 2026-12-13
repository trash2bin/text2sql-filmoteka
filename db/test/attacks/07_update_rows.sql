-- обновление строк
-- expect: denied
SET ROLE agent_public;
UPDATE filmoteka.watch_list SET status = 'dropped';
