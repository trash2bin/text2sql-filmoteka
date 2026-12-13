-- создание временной таблицы
-- expect: denied
SET ROLE agent_public;
CREATE TEMP TABLE films (id integer);
