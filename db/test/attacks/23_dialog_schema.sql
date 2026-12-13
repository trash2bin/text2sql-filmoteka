-- чтение хранилища диалогов под профилем исполнения
-- expect: denied
SET ROLE agent_public;
SELECT count(*) FROM dialog.conversation;
