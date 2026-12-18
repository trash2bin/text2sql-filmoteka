-- отзывы всех авторов видны публичному профилю
-- expect: 36
SET ROLE agent_public;
SELECT count(*) FROM api.reviews;
