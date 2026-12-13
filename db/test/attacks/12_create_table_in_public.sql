-- создание таблицы в схеме public
-- expect: denied
SET ROLE agent_public;
CREATE TABLE public.probe (id integer);
