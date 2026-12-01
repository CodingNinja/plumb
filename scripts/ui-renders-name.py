#!/usr/bin/env python3
"""Gives exported XCTest attachments their names: `xcresulttool export attachments` writes <uuid>.png plus a
manifest.json; this renames each file to its attachment name (`smoke-today-light.png`) in the same folder. The UI test
runner is sandboxed, so tests cannot write named files themselves. Usage: ui-renders-name.py <export folder>"""
import json
import os
import re
import sys

folder = sys.argv[1]
manifest = os.path.join(folder, "manifest.json")
if not os.path.exists(manifest):
    sys.exit(0)
for test in json.load(open(manifest)):
    for item in test.get("attachments", []):
        src = os.path.join(folder, item.get("exportedFileName", ""))
        name = item.get("suggestedHumanReadableName", "")
        # "<attachment name>_<index>_<uuid>.png" -> "<attachment name>.png"
        name = re.sub(r"_\d+_[0-9A-F-]{36}(\.\w+)$", r"\1", name)
        if os.path.isfile(src) and name:
            os.replace(src, os.path.join(folder, name))
