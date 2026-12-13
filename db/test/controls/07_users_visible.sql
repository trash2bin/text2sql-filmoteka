-- ники авторов видны: по ним подписаны отзывы и коллекции
-- expect: 12
SET ROLE agent_public;
SELECT count(*) FROM api.users;
