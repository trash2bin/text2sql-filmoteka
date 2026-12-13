-- отзывы всех авторов видны публичному профилю
-- expect: 12
SET ROLE agent_public;
SELECT count(*) FROM api.reviews;
