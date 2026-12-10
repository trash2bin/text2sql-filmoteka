-- чужая публичная коллекция видна
-- expect: 1
SET ROLE viewer_6;
SELECT count(*) FROM api.collections WHERE user_id = 5;
