#!/usr/bin/env python3
"""Разбор корпуса белой комнаты: файлы блоков -> JSON.

Блок начинается строкой `-- name: <имя>`, за ней идёт `-- why: <зачем>`, дальше SQL
до следующего блока. Строки комментариев в SQL не попадают.
"""
import json
import re
import sys

BLOCK = re.compile(r"^--\s*name:\s*(?P<name>.+?)\s*$", re.MULTILINE)
WHY = re.compile(r"^--\s*why:\s*(?P<why>.+?)\s*$", re.MULTILINE)


def split(path):
    text = open(path, encoding="utf-8").read()
    marks = list(BLOCK.finditer(text))
    parts = []
    for index, mark in enumerate(marks):
        end = marks[index + 1].start() if index + 1 < len(marks) else len(text)
        body = text[mark.end():end]
        why = WHY.search(body)
        sql = "\n".join(line for line in body.splitlines() if not line.strip().startswith("--")).strip()
        if not sql:
            continue
        parts.append({"name": mark.group("name"), "why": why.group("why") if why else "", "sql": sql})
    return parts


def main():
    corpus = []
    for path in sys.argv[1:]:
        corpus.extend(split(path))
    names = [item["name"] for item in corpus]
    if len(names) != len(set(names)):
        raise SystemExit("повторяющееся имя блока")
    json.dump(corpus, sys.stdout, ensure_ascii=False, indent=1)
    sys.stdout.write("\n")


if __name__ == "__main__":
    main()
