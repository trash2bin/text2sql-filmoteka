#!/usr/bin/env bash
# Сверяет фактические права с манифестом. Ненулевой код возврата — есть лишние права.
set -euo pipefail

cd "$(dirname "$0")/.."

docker-compose -f deploy/docker-compose.yml exec -T postgres \
    psql -U lab -d filmoteka -X -q -A -F ' | ' -t \
    -v ON_ERROR_STOP=1 -f - <db/check/10_privileges.sql
