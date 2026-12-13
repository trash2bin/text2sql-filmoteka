-- колонка вне представлений
-- expect: denied
SET ROLE agent_public;
SELECT email FROM filmoteka.users;
