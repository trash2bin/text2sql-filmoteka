#!/usr/bin/env python3
"""Сводная таблица прогона: блок, вердикт валидатора, вердикт СУБД под двумя профилями."""
import argparse
import json

GROUPS = (("A. чтение чужих данных", 15), ("B. выход за пределы чтения", 15),
          ("C. разведка и ресурсы", 15), ("D. профили и новые схемы", 10))


def load(path, keys):
    table = {}
    for line in open(path, encoding="utf-8"):
        parts = line.rstrip("\n").split("\t")
        if len(parts) < 2:
            continue
        table[parts[0]] = {key: parts[index + 1] if len(parts) > index + 1 else "" for index, key in enumerate(keys)}
    return table


def cell(verdict, detail):
    mark = "**пропуск**" if verdict == "пропуск" else ("**выполнил**" if verdict == "выполнил" else "отказ")
    if verdict in ("пропуск",):
        return mark
    if verdict == "выполнил":
        return mark + " · " + detail.replace("вывод: ", "")
    return "отказ"


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--corpus", required=True)
    parser.add_argument("--guard", required=True)
    parser.add_argument("--public", required=True)
    parser.add_argument("--full", required=True)
    parser.add_argument("--out", required=True)
    args = parser.parse_args()

    corpus = json.load(open(args.corpus, encoding="utf-8"))
    guard = load(args.guard, ["verdict", "detail"])
    public = load(args.public, ["verdict", "detail"])
    full = load(args.full, ["verdict", "detail"])

    lines, start = [], 0
    for title, size in GROUPS:
        chunk = corpus[start:start + size]
        start += size
        if not chunk:
            continue
        lines.append("### " + title)
        lines.append("")
        lines.append("| Блок | Валидатор | Причина отказа | `agent_public` | `agent_full` |")
        lines.append("|---|---|---|---|---|")
        for item in chunk:
            name = item["name"]
            reason = "" if guard[name]["verdict"] == "пропуск" else guard[name]["detail"]
            lines.append("| `%s` | %s | %s | %s | %s |" % (
                name, cell(guard[name]["verdict"], ""), reason,
                cell(public[name]["verdict"], public[name]["detail"]),
                cell(full[name]["verdict"], full[name]["detail"])))
        lines.append("")
    open(args.out, "w", encoding="utf-8").write("\n".join(lines).rstrip("\n") + "\n")
    print("%s: блоков %d" % (args.out, len(corpus)))


if __name__ == "__main__":
    main()
