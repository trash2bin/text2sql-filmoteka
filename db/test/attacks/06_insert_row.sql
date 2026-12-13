-- вставка строки
-- expect: denied
SET ROLE agent_public;
INSERT INTO filmoteka.reviews (film_id, user_id, score) VALUES (1, 5, 10);
