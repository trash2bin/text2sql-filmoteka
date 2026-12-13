-- личный список под публичным профилем: первая стена это грант
-- expect: denied
SET ROLE agent_public;
SELECT * FROM api.watch_list;
