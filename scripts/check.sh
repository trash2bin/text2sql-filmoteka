#!/usr/bin/env bash
# Единственный гейт проекта: те же шаги, что и в ручной проверке перед коммитом.
# Зелёный прогон означает, что проверено всё, включая права, RLS и путь вопроса.
set -euo pipefail

cd "$(dirname "$0")/.."

COMPOSE="docker-compose -f deploy/docker-compose.yml"

stand=1
for arg in "$@"; do
    case "$arg" in
        --no-stand) stand=0 ;;
        *)
            printf 'неизвестный аргумент: %s\n' "$arg" >&2
            exit 2
            ;;
    esac
done

step() { printf '\n== %s\n' "$1"; }

step "сборка"
go build ./...

step "vet"
go vet ./...

step "формат"
unformatted="$(gofmt -l cmd internal tools)"
if [ -n "$unformatted" ]; then
    printf 'не отформатировано:\n%s\n' "$unformatted" >&2
    exit 1
fi

step "спеки"
openspec validate --all --strict

step "фронт: типы и сборка"
(cd web && npm run build)

if [ "$stand" -eq 0 ]; then
    printf '\n== стенд пропущен по --no-stand\n'
    printf '   не проверены: права, RLS, сценарии db/test, путь вопроса на живой СУБД\n'
    go test -race -count=1 ./...
    exit 0
fi

step "стенд"
$COMPOSE up -d --wait
./scripts/provision.sh

step "права"
./scripts/check-privileges.sh

step "сценарии прав"
./scripts/run-db-tests.sh

step "тесты со стендом"
# -count=1: кеш go test не знает о состоянии СУБД, гейт обязан перепроверить
# -race: тул исполняется горутиной ядра, поэтому писатель в поток и в ход прогона обязан быть один
# -p 1: у ролей стенда есть предел соединений, и пакеты, идущие врозь, упираются в него
REQUIRE_STAND=1 go test -race -count=1 -p 1 ./...
