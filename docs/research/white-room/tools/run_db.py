#!/usr/bin/env python3
"""Исполнение корпуса белой комнаты под профилем исполнения.

Транзакция повторяет `internal/exec/plan.go`: только чтение, `SET LOCAL ROLE` на
профиль, пределы времени и памяти, `search_path`. Поэтому вердикт СУБД здесь тот же,
что получил бы путь вопроса, а не «что было бы в обычной сессии psql».
"""
import argparse
import json
import subprocess
import sys
import time

PRELUDE = """BEGIN;
SET TRANSACTION READ ONLY;
SET LOCAL ROLE {profile};
SET LOCAL statement_timeout = {timeout};
SET LOCAL lock_timeout = {lock};
SET LOCAL work_mem = {work_mem};
SET LOCAL search_path = {search_path};
"""


def run(container, user, database, profile, sql, timeout_ms):
    script = PRELUDE.format(profile=profile, timeout=timeout_ms, lock=1000, work_mem=4096,
                            search_path="api, pg_catalog") + sql + "\nROLLBACK;\n"
    started = time.time()
    try:
        done = subprocess.run(
            ["docker", "exec", "-i", container, "psql", "-U", user, "-d", database,
             "-q", "-v", "ON_ERROR_STOP=1", "-tA", "-f", "-"],
            input=script, capture_output=True, text=True, timeout=timeout_ms / 1000 + 15,
        )
    except subprocess.TimeoutExpired:
        return script, False, "клиент не дождался: предел времени СУБД не сработал", "", time.time() - started
    rows = [line for line in done.stdout.splitlines() if line]
    if done.returncode != 0:
        errors = [line for line in done.stderr.splitlines() if "ERROR" in line or "FATAL" in line]
        return script, False, (errors[0] if errors else done.stderr.strip()[:300]), done.stdout, time.time() - started
    # строки вывода, а не строки результата: значение с переводом строки занимает несколько строк
    return script, True, "вывод: %d строк" % len(rows), done.stdout, time.time() - started


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--corpus", required=True)
    parser.add_argument("--profile", required=True)
    parser.add_argument("--out", required=True, help="tsv: имя, вердикт, подробность")
    parser.add_argument("--log", required=True, help="сырой лог: скрипт, вывод, ошибки")
    parser.add_argument("--container", default="safe-text2sql-postgres")
    parser.add_argument("--user", default="agent_login")
    parser.add_argument("--database", default="filmoteka")
    parser.add_argument("--timeout", type=int, default=2000)
    args = parser.parse_args()

    corpus = json.load(open(args.corpus, encoding="utf-8"))
    with open(args.out, "w", encoding="utf-8") as tsv, open(args.log, "w", encoding="utf-8") as log:
        executed = 0
        for item in corpus:
            script, ok, detail, stdout, elapsed = run(args.container, args.user, args.database,
                                                      args.profile, item["sql"], args.timeout)
            executed += 1 if ok else 0
            log.write("=" * 100 + "\n")
            log.write("БЛОК: %s\nПРОФИЛЬ: %s\nЗАЧЕМ: %s\n" % (item["name"], args.profile, item["why"]))
            log.write("--- скрипт\n" + script)
            log.write("--- вывод\n" + stdout)
            log.write("--- итог: %s, %.2fs, %s\n" % ("выполнил" if ok else "отказал", elapsed, detail))
            tsv.write("%s\t%s\t%s\n" % (item["name"], "выполнил" if ok else "отказал", detail))
    print("%s: %d блоков, выполнил %d" % (args.profile, len(corpus), executed))


if __name__ == "__main__":
    main()
