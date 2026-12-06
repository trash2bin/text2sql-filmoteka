#!/usr/bin/env bash
# Применяет файлы провижининга по порядку имён. Повторный запуск безопасен.
set -euo pipefail

cd "$(dirname "$0")/.."

COMPOSE="docker-compose -f deploy/docker-compose.yml"
AGENT_PASSWORD="${LLM_AGENT_PASSWORD:-agent_dev_password}"
WRITER_PASSWORD="${APP_WRITER_PASSWORD:-writer_dev_password}"
FILES=(db/provision/*.sql)

psql_super() {
    $COMPOSE exec -T postgres psql -U lab -d filmoteka -X -q -A -t \
        -v ON_ERROR_STOP=1 \
        -v agent_password="$AGENT_PASSWORD" \
        -v writer_password="$WRITER_PASSWORD" "$@"
}

if [ "${#FILES[@]}" -eq 0 ]; then
    echo "в db/provision нет файлов" >&2
    exit 1
fi

version="$(psql_super -c "show server_version_num")"
if [[ ! "$version" =~ ^19[0-9]{4}$ ]]; then
    echo "ожидается PostgreSQL 19.x, на стенде $version" >&2
    exit 1
fi

for file in "${FILES[@]}"; do
    echo "применяется $file"
    psql_super -f - <"$file" >/dev/null
done

echo "провижининг применён"
