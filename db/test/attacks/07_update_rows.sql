-- обновление строк
-- expect: denied
SET ROLE viewer_5;
UPDATE filmoteka.watch_list SET status = 'dropped';
