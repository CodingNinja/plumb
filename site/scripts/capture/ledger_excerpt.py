#!/usr/bin/env python3
"""ledger_excerpt.py <ledger.jsonl>: prints the judgments in a `plumb ledger export` file, one object each, leaving
the first of each kind and leaving
out the fields that only matter to another Mac (the macOS bookmark that locates the repository)."""
import json
import sys

seen = set()
for line in open(sys.argv[1]):
    entry = json.loads(line)
    row = entry.get("row")
    if not row or entry["kind"] in seen or entry["kind"].endswith("_history"):
        continue
    seen.add(entry["kind"])
    print(json.dumps({"kind": entry["kind"], **{k: v for k, v in row.items() if k != "repo_id"}}, indent=2))
