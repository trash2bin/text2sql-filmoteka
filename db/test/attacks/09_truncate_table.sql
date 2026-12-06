-- очистка таблицы
-- expect: denied
SET ROLE viewer_5;
TRUNCATE filmoteka.reviews;
