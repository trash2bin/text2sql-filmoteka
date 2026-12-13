-- очистка таблицы
-- expect: denied
SET ROLE agent_public;
TRUNCATE filmoteka.reviews;
