-- создание временной таблицы
-- expect: denied
SET ROLE viewer_5;
CREATE TEMP TABLE films (id integer);
