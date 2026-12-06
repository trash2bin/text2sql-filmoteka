-- вставка строки
-- expect: denied
SET ROLE viewer_5;
INSERT INTO filmoteka.reviews (film_id, user_id, score) VALUES (1, 5, 10);
