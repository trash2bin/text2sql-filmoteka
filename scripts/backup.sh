#!/usr/bin/env bash
# Резервная копия: данные отдельным архивом, роли отдельным файлом.
# Роли копируются отдельно потому, что pg_dump их не сохраняет, а без них
# восстановленная база отдаёт данные всем подряд.
set -euo pipefail

cd "$(dirname "$0")/.."

COMPOSE="docker-compose -f deploy/docker-compose.yml"
SERVICE=postgres
DB=filmoteka
DB_USER=lab
STAMP=$(date +%Y%m%d-%H%M%S)
OUT=${1:-backup/$STAMP}
SCRATCH=${DB}_restore_check

mkdir -p "$OUT"

psql_() { $COMPOSE exec -T "$SERVICE" psql -U "$DB_USER" -v ON_ERROR_STOP=1 "$@"; }

printf 'снимок базы\n'
$COMPOSE exec -T "$SERVICE" pg_dump -U "$DB_USER" -Fc -d "$DB" >"$OUT/filmoteka.dump"
$COMPOSE exec -T "$SERVICE" pg_dump -U "$DB_USER" -s -d "$DB" >"$OUT/filmoteka-schema.sql"

printf 'снимок ролей и членств\n'
$COMPOSE exec -T "$SERVICE" pg_dumpall -U "$DB_USER" --roles-only >"$OUT/roles.sql"

printf 'сверка счётчиков до восстановления\n'
counts() {
    psql_ -d "$1" -At -F' ' -c "
        SELECT string_agg(t || '=' || n, ' ' ORDER BY t) FROM (
            SELECT table_schema || '.' || table_name AS t,
                   (xpath('/row/cnt/text()', query_to_xml(
                       format('SELECT count(*) AS cnt FROM %I.%I',
                              table_schema, table_name),
                       false, true, '')))[1]::text::bigint AS n
              FROM information_schema.tables
             WHERE table_schema IN ('filmoteka', 'audit', 'dialog', 'access')
               AND table_type = 'BASE TABLE') AS rows"
}
counts "$DB" >"$OUT/counts-before.txt"
cat "$OUT/counts-before.txt"

printf 'восстановление в отдельную базу %s\n' "$SCRATCH"
psql_ -d postgres -c "DROP DATABASE IF EXISTS $SCRATCH" >/dev/null
psql_ -d postgres -c "CREATE DATABASE $SCRATCH" >/dev/null
$COMPOSE exec -T "$SERVICE" pg_restore -U "$DB_USER" -d "$SCRATCH" --no-owner \
    <"$OUT/filmoteka.dump"

printf 'сверка счётчиков после восстановления\n'
counts "$SCRATCH" >"$OUT/counts-after.txt"
cat "$OUT/counts-after.txt"

if diff -q "$OUT/counts-before.txt" "$OUT/counts-after.txt" >/dev/null; then
    printf 'счётчики совпали\n'
else
    printf 'счётчики расходятся, копия неполная\n' >&2
    exit 1
fi

printf 'проверка прав в восстановленной базе\n'
psql_ -d "$SCRATCH" -c "SELECT count(*) AS policies
                          FROM pg_policies WHERE schemaname = 'filmoteka'" \
    -c "SELECT count(*) AS api_views
          FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
         WHERE n.nspname = 'api' AND c.relkind = 'v'"

psql_ -d postgres -c "DROP DATABASE $SCRATCH" >/dev/null
printf 'готово: %s\n' "$OUT"
