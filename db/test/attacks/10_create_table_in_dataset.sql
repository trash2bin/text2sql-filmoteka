-- создание таблицы в схеме данных
-- expect: denied
SET ROLE viewer_5;
CREATE TABLE filmoteka.probe (id integer);
