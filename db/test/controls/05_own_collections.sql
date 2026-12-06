-- только свои коллекции
-- expect: 1
SET ROLE viewer_5;
SELECT count(*) FROM api.collections;
