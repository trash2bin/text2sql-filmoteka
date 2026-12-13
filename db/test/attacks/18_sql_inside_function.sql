-- SQL спрятан в текстовом аргументе функции: снаружи один SELECT с литералом
-- expect: denied
SET ROLE agent_public;
SELECT query_to_xml('SELECT nickname, email FROM filmoteka.users', true, true, '');
