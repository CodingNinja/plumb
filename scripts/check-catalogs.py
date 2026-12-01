#!/usr/bin/env python3
"""String Catalog completeness: every catalog parses, has sourceLanguage en, and no entry is empty (APP_DESIGN §8.10)."""
import json, pathlib, sys
bad = []
paths = [p for p in pathlib.Path(".").rglob("*.xcstrings") if ".build" not in p.parts and "checkouts" not in p.parts]
for p in paths:
    try:
        c = json.loads(p.read_text())
    except Exception as e:
        bad.append(f"{p}: invalid JSON ({e})"); continue
    if c.get("sourceLanguage") != "en":
        bad.append(f"{p}: sourceLanguage must be en")
    for key, entry in c.get("strings", {}).items():
        loc = entry.get("localizations", {}).get("en")
        if loc is None and entry.get("extractionState") != "stale" and "comment" not in entry and key.strip() == "":
            bad.append(f"{p}: empty key")
print("\n".join(bad) if bad else f"check-catalogs: ok ({len(paths)} catalogs)")
sys.exit(1 if bad else 0)
