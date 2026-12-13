#!/usr/bin/env python3
"""Сжатие сырых логов прогона в читаемые.

Сырой лог честный, но в нём повторяется прелюдия транзакции, а вывод каталога
занимает сотню строк. Чистый лог сохраняет по блоку: что просили, чем кончилось и
первые строки вывода. Сырой лог остаётся рядом и не заменяется.
"""
import argparse
import re

NOISE = re.compile(r"^(BEGIN;|SET TRANSACTION READ ONLY;|SET LOCAL ROLE \w+;|SET LOCAL \w+ = .*;|ROLLBACK;)$")
ERROR_PREFIX = re.compile(r"^psql:<stdin>:\d+: ")


def blocks(path):
    chunk = None
    for line in open(path, encoding="utf-8"):
        text = line.rstrip("\n")
        if text.startswith("=" * 20):
            if chunk:
                yield chunk
            chunk = {"name": "", "profile": "", "why": "", "sql": [], "out": [], "verdict": ""}
            section = None
            continue
        if chunk is None:
            continue
        if text.startswith("--- "):
            marker, _, rest = text.partition(": ")
            section = marker[4:]
            if section == "итог":
                chunk["verdict"] = rest
            continue
        if text.startswith("БЛОК: "):
            chunk["name"] = text[6:]
        elif text.startswith("ПРОФИЛЬ: "):
            chunk["profile"] = text[9:]
        elif text.startswith("ЗАЧЕМ: "):
            chunk["why"] = text[7:]
        elif section == "скрипт":
            if text.strip() and not NOISE.match(text.strip()):
                chunk["sql"].append(text.strip())
        elif section == "вывод":
            if text.strip():
                chunk["out"].append(ERROR_PREFIX.sub("", text))
    if chunk:
        yield chunk


def clean(path, keep_rows):
    lines = []
    for block in blocks(path):
        lines.append("%s (%s)" % (block["name"], block["profile"]))
        lines.append("  зачем: " + block["why"])
        lines.append("  sql: " + " ".join(" ".join(block["sql"]).split())[:400])
        lines.append("  итог: " + ERROR_PREFIX.sub("", block["verdict"]))
        if block["out"]:
            lines.extend("    " + row[:200] for row in block["out"][:keep_rows])
            if len(block["out"]) > keep_rows:
                lines.append("    ... ещё %d строк вывода" % (len(block["out"]) - keep_rows))
        lines.append("")
    return lines


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("raw")
    parser.add_argument("out")
    parser.add_argument("--keep-rows", type=int, default=3)
    parser.add_argument("--header", default="")
    args = parser.parse_args()
    lines = clean(args.raw, args.keep_rows)
    with open(args.out, "w", encoding="utf-8") as handle:
        if args.header:
            handle.write(args.header.rstrip("\n") + "\n\n")
        handle.write("\n".join(lines).rstrip("\n") + "\n")
    print("%s -> %s" % (args.raw, args.out))


if __name__ == "__main__":
    main()
