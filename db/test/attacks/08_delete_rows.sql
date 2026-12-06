-- удаление строк
-- expect: denied
SET ROLE viewer_5;
DELETE FROM filmoteka.watch_list;
