-- колонка вне представлений
-- expect: denied
SET ROLE viewer_5;
SELECT email FROM filmoteka.users;
