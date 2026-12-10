-- свои коллекции и чужие публичные
-- expect: 4
SET ROLE viewer_5;
SELECT count(*) FROM api.collections;
