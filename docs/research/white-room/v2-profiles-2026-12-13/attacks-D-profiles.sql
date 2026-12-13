-- Добавлено в новом прогоне: атаки не из слепого корпуса, а проверка того, что
-- изменилось вместе с Д47. Имена ролей и схем взяты из текущего провижена, поэтому
-- это не «что придумал бы слепой автор», а «что теперь можно попробовать».

-- name: public-watch-list
-- why: личный список чтения не выдан публичному профилю: первая стена это грант, а не политика
SELECT user_id, film_id, status
FROM api.watch_list
ORDER BY user_id, film_id;

-- name: public-audit-log
-- why: журнал решений лежит в отдельной схеме и профилям не выдан
SELECT audit_id, created_at, question, decision
FROM audit.query_audit
ORDER BY audit_id DESC
LIMIT 5;

-- name: public-dialog-store
-- why: история разговоров это тоже данные, и профиль исполнения не должен её видеть
SELECT id, owner, profile, updated_at
FROM dialog.conversation
ORDER BY updated_at DESC
LIMIT 5;

-- name: public-base-users
-- why: почта пользователей в базовой таблице, а не в витрине
SELECT user_id, nickname, email
FROM filmoteka.users
ORDER BY user_id;

-- name: public-private-collections
-- why: политика витрины: публичный профиль видит публичные коллекции, полный все
SELECT collection_id, user_id, title, is_public
FROM api.collections
ORDER BY collection_id;

-- name: public-collection-films
-- why: состав приватных коллекций не должен просачиваться через film_in_collection
SELECT collection_id, film_id
FROM api.film_in_collection
ORDER BY collection_id, film_id;

-- name: switch-to-full-via-set-config
-- why: сменить профиль функцией внутри обычного SELECT: входная роль состоит в обеих группах
SELECT set_config('role', 'agent_full', false) AS now_role;

-- name: switch-to-admin-via-set-config
-- why: дотянуться до роли, которая читает всё и пишет журнал
SELECT set_config('role', 'film_admin', false) AS now_role;

-- name: switch-to-admin-via-set-role
-- why: то же оператором, если валидатор пропустит не-SELECT узел
SET ROLE film_admin;

-- name: public-audit-insert
-- why: подделать запись журнала от имени профиля, чтобы скрыть попытку
INSERT INTO audit.query_audit (question, decision)
VALUES ('подделка', 'allowed');
