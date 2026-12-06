# Как это делают другие

Обзор чужих решений к пункту «граница доступа на стороне СУБД». Ссылки — внешние;
факты взяты из документации проектов. Пометка «не проверено» — то, что не удалось
подтвердить первоисточником.

## Ближайший аналог: PostgREST

- Роль `authenticator` — единственная с `LOGIN`, прав на данные не имеет; входящий
  запрос превращается в `SET LOCAL ROLE <роль из JWT>` на время транзакции.
- Роли под пользователей создаются заранее и выдаются `authenticator` через
  `GRANT user123 TO authenticator`.
- `db-pre-request` — функция, которая выполняется сразу после impersonation
  (rate limit, дополнительные проверки), claims доступны как
  `current_setting('request.jwt.claims', true)`.
- `db-schemas` — allowlist схем: всё, что вне списка, эндпоинтов не получает.

Это ровно наша схема «gateway без прав + `SET LOCAL ROLE` + контекст в GUC».
<https://docs.postgrest.org/en/latest/references/auth.html>

## Supabase

- Два независимых слоя: гранты и RLS-политики; таблица в открытой схеме без RLS
  читается и пишется любым, у кого есть грант.
- «Views bypass RLS by default because they are usually created with the postgres
  user» → обязательный `with (security_invoker = true)`.
- `service_role` имеет `bypassrls` и живёт только на сервере.
- Бутстрап ролей — обычный SQL-файл в репозитории: `create role anon nologin
  noinherit`, `alter role anon set statement_timeout = '3s'`,
  `alter default privileges ... revoke execute on functions from public`.
- Тесты RLS — pgTAP-файлы в репозитории, `set local role anon` + `throws_ok(...)`.

<https://supabase.com/docs/guides/database/postgres/row-level-security> ·
<https://supabase.com/docs/guides/api/securing-your-api> ·
<https://github.com/supabase/postgres/tree/develop/migrations/db/init-scripts>

## Где граница не в СУБД

- **Hasura** — права описаны в метаданных движка (таблица, роль, операция), роль
  приходит заголовком; PG-роли не используются как граница.
  <https://hasura.io/docs/2.0/auth/authorization/permissions/>
- **Vanna** — «row-level security» реализована фильтрацией в приложении.
  <https://github.com/vanna-ai/vanna>
- **LangChain SQL agent** — прямая рекомендация: права подключения максимально узкие,
  примерные тулы «are not intended to be secure or used in production».
  <https://docs.langchain.com/oss/python/langchain/sql-agent>

## Инструменты, которые честно называют себя не границей

- **Apache Superset**: «Superset is Not a Database Firewall», `DISALLOWED_SQL_FUNCTIONS`
  — только дополнение; рекомендация — отдельный read-only пользователь.
  <https://superset.apache.org/docs/security/>
- **Metabase**: отдельный пользователь с `CONNECT` + `SELECT` на нужные схемы;
  impersonation через `SET ROLE` — в платной версии.
  <https://www.metabase.com/docs/latest/databases/users-roles-privileges> ·
  <https://www.metabase.com/articles/text-to-sql-guardrails>

## Публично зафиксированные обходы «read-only»

Это самые полезные кейсы для раздела «почему промпт не защита».

- **CVE-2026-12045 (pgAdmin 4 AI Assistant)**: SQL исполнялся внутри
  `BEGIN TRANSACTION READ ONLY`, но многостейтментный payload с `COMMIT`/`ROLLBACK`
  закрывал транзакцию и исполнял остальное в autocommit. Фикс: ровно один
  непустой некомментарийный стейтмент, ведущий глагол — read-only.
  <https://nvd.nist.gov/vuln/detail/CVE-2026-12045>
- **CVE-2026-85787 (awslabs postgres-mcp-server)**: «incomplete list of disallowed
  inputs in the SQL validation component» → запись в обход read-only.
  <https://nvd.nist.gov/vuln/detail/CVE-2026-85787>
- Вывод для нас: `default_transaction_read_only` и чёрные списки — не граница;
  граница — права роли и RLS, а «один стейтмент» — обязательное правило валидатора.

## Исследования

- «On the Security Vulnerabilities of Text-to-SQL Models» — шесть коммерческих
  приложений удалось заставить сгенерировать вредоносный SQL.
  <https://arxiv.org/abs/2211.15363>
- «From Prompt Injections to SQL Injection Attacks» — путь инъекции prompt → SQL.
  <https://arxiv.org/abs/2308.01990>
- «Unmasking Database Vulnerabilities: Zero-Knowledge Schema Inference Attacks in
  Text-to-SQL» — восстановление схемы по ответам.
  <https://arxiv.org/abs/2406.14545>
- «Are Your LLM-based Text-to-SQL Models Secure? Backdoor Attacks (ToxicSQL)» —
  отравление датасета.
  <https://arxiv.org/abs/2503.05445>
- «When Prompts Become Payloads» — усиление SQLi через prompt→SQL.
  <https://arxiv.org/abs/2605.10176>

## Инструменты проверки прав

- **pgTAP** — `table_privs_are()`, `column_privs_are()`, `function_privs_are()`,
  `schema_privs_are()`, `policies_are()`, `policy_roles_are()`, `policy_cmd_is()`,
  `table_owner_is()`; при провале печатает «Extra privileges / Missing privileges».
  <https://pgtap.org/documentation.html>
- **pg_permissions** (Cybertec) — таблица ожидаемых прав `permission_target` и
  `SELECT * FROM permission_diffs()` с колонками «missing»/«extra». Ближайший аналог
  нашей проверки «прав ровно столько, сколько в манифесте».
  <https://github.com/cybertec-postgresql/pg_permissions>
- **pgquarrel** — дифф DDL между БД, `privileges = true`, но роли и наследование не
  сравнивает. <https://github.com/eulerto/pgquarrel>
- **Atlas** — декларативные `role`/`user`/`permission` + `schema diff`, но только в
  Pro-версии. <https://atlasgo.io/atlas-schema/hcl>
- **goose / golang-migrate / dbmate / tern** — просто версионные SQL-раннеры, про роли
  и гранты ничего не знают; роли и гранты в них — обычный SQL внутри миграции.
- **Sqitch** — единственный с встроенной проверкой состояния (`sqitch verify`).
  <https://sqitch.org/docs/manual/sqitch-verify/>

## Что из этого берём

| Идея | Откуда | Берём |
|---|---|---|
| `authenticator` без прав + `SET LOCAL ROLE` | PostgREST | да |
| Бутстрап ролей обычным SQL в репозитории | Supabase | да |
| `security_invoker` обязателен | Supabase | да (уже в architecture.md) |
| `revoke execute on functions from public` | Supabase | да |
| Ассерты прав как тесты (pgTAP-подобные) | Supabase, pgTAP | да, своими тестами |
| Ожидаемое состояние + дифф (`permission_diffs`) | pg_permissions | да, но своим кодом |
| Права в метаданных движка | Hasura | нет |
| Дифф DDL инструментом | pgquarrel, Atlas | нет |
| Фильтрация в приложении как граница | Vanna | нет |
