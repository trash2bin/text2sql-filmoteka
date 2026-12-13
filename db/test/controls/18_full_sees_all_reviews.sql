-- полный профиль видит те же отзывы, что и публичный: отзывы не личные
-- expect: 12
SET ROLE agent_full;
SELECT count(*) FROM api.reviews;
