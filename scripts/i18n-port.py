#!/usr/bin/env python3
"""Copy client (svelte-i18n) strings to the server lang files during the UI
migration. ICU placeholders become Goravel ones ({name} -> :name) and simple
ICU plurals become Goravel choices.

    scripts/i18n-port.py team.dashboard activity app.chart=ui.chart

A plain path keeps its key (team.dashboard -> lang/*/team.json "dashboard");
src=dst copies to another key. Client strings overwrite the same server keys;
server-only keys are kept (deep merge).
"""
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
PLURAL = re.compile(r"^\{(\w+), plural,(.*)\}$", re.S)
BRANCH = re.compile(r"(=\d+|zero|one|two|few|many|other)\s*\{([^{}]*)\}")


def convert(text):
    match = PLURAL.match(text.strip())
    if match:
        var, body = match.groups()
        forms = dict(BRANCH.findall(body))
        def norm(s):
            return re.sub(r"\{(\w+)\}", r":\1", s.replace("#", ":" + var)).strip()
        parts = []
        if "=0" in forms:
            parts.append("{0} " + norm(forms["=0"]))
        if "one" in forms:
            parts.append("{1} " + norm(forms["one"]))
        start = 2 if "one" in forms else (1 if "=0" in forms else 0)
        parts.append("[%d,*] %s" % (start, norm(forms.get("other", ""))))
        return "|".join(parts)
    return re.sub(r"\{(\w+)\}", r":\1", text)


def walk(node):
    if isinstance(node, dict):
        return {k: walk(v) for k, v in node.items()}
    return convert(node) if isinstance(node, str) else node


def get(tree, path):
    for part in path.split("."):
        tree = tree[part]
    return tree


def merge(base, extra):
    """Deep merge: client strings win, server-only keys survive."""
    for key, value in extra.items():
        if isinstance(value, dict) and isinstance(base.get(key), dict):
            merge(base[key], value)
        else:
            base[key] = value
    return base


def put(tree, path, value):
    parts = path.split(".")
    for part in parts[:-1]:
        tree = tree.setdefault(part, {})
    if isinstance(value, dict) and isinstance(tree.get(parts[-1]), dict):
        merge(tree[parts[-1]], value)
    else:
        tree[parts[-1]] = value


for locale in ("en", "id"):
    client = json.loads((ROOT / f"resources/js/lib/i18n/{locale}.json").read_text())
    for spec in sys.argv[1:]:
        src, _, dst = spec.partition("=")
        dst = dst or src
        file, _, key = dst.partition(".")
        target = ROOT / f"lang/{locale}/{file}.json"
        data = json.loads(target.read_text()) if target.exists() else {}
        value = walk(get(client, src))
        if key:
            put(data, key, value)
        else:
            data = merge(data, value) if isinstance(value, dict) else value
        target.write_text(json.dumps(data, ensure_ascii=False, indent=2) + "\n")
        print(f"{locale}: {src} -> lang/{locale}/{file}.json{('#' + key) if key else ''}")
