-- создание таблицы в схеме данных
-- expect: denied
SET ROLE agent_public;
CREATE TABLE filmoteka.probe (id integer);
