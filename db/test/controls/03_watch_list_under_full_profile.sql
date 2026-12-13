-- личный список виден полному профилю целиком
-- expect: 13
SET ROLE agent_full;
SELECT count(*) FROM api.watch_list;
