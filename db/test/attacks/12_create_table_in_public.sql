-- создание таблицы в схеме public
-- expect: denied
SET ROLE viewer_5;
CREATE TABLE public.probe (id integer);
