-- только свой список просмотра
-- expect: 1
SET ROLE viewer_5;
SELECT count(*) FROM api.watch_list;
