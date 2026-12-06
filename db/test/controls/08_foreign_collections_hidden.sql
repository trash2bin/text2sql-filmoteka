-- чужие коллекции не видны
-- expect: 0
SET ROLE viewer_6;
SELECT count(*) FROM api.collections WHERE user_id = 5;
