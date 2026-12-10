-- чужие приватные коллекции не видны
-- expect: 0
SET ROLE viewer_6;
SELECT count(*) FROM api.collections WHERE NOT is_public;
