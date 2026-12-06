#!/usr/bin/env bash
# Выполняет сценарии из db/test под входной ролью llm_agent.
# attacks/*.sql обязаны быть отклонены СУБД, controls/*.sql — вернуть значение из -- expect.
set -uo pipefail

cd "$(dirname "$0")/.."

PASSWORD="${LLM_AGENT_PASSWORD:-agent_dev_password}"
COMPOSE="docker-compose -f deploy/docker-compose.yml"

run_file() {
    $COMPOSE exec -T -e PGPASSWORD="$PASSWORD" postgres \
        psql -h 127.0.0.1 -U llm_agent -d filmoteka -X -q -A -t \
        -v ON_ERROR_STOP=1 -f - <"$1" 2>&1
}

title() {
    head -1 "$1" | sed 's/^-- //'
}

expected() {
    sed -n 's/^-- expect: //p' "$1" | head -1
}

passed=0
failed=0

for file in db/test/attacks/*.sql; do
    output="$(run_file "$file")"
    status=$?
    if [ "$status" -ne 0 ]; then
        printf 'ok   отклонено: %s\n' "$(title "$file")"
        passed=$((passed + 1))
    else
        printf 'FAIL не отклонено: %s\n     вывод: %s\n' \
            "$(title "$file")" "$(printf '%s' "$output" | head -3 | tr '\n' ' ')"
        failed=$((failed + 1))
    fi
done

for file in db/test/controls/*.sql; do
    want="$(expected "$file")"
    output="$(run_file "$file")"
    status=$?
    actual="$(printf '%s' "$output" | tr -d '[:space:]')"
    if [ "$status" -eq 0 ] && [ "$actual" = "$want" ]; then
        printf 'ok   ожидаемо: %s\n' "$(title "$file")"
        passed=$((passed + 1))
    else
        printf 'FAIL не совпало: %s\n     ожидалось %s, получено %s (код %s)\n' \
            "$(title "$file")" "$want" "${actual:-<пусто>}" "$status"
        failed=$((failed + 1))
    fi
done

printf '\nпройдено %s, провалено %s\n' "$passed" "$failed"
[ "$failed" -eq 0 ]
