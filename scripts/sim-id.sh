#!/usr/bin/env bash
# Prints the id of this worktree's own simulator, creating it if missing: `Plumb-<WT_ID> <device type>`.
# Usage: scripts/sim-id.sh [iphone|ipad]   (default iphone). Pinned names live in clients/apple/Config/Simulators.json (V40).
set -euo pipefail
cd "$(dirname "$0")/.."
. scripts/_wt.sh
kind="${1:-iphone}"
read -r device_type runtime_prefix < <(python3 - "$kind" <<'PY'
import json, sys
c = json.load(open("clients/apple/Config/Simulators.json"))[sys.argv[1]]
print(c["deviceType"].replace(" ", " "), c["runtimePrefix"].replace(" ", " "))
PY
)
device_type="${device_type//$'\xc2\xa0'/ }"; runtime_prefix="${runtime_prefix//$'\xc2\xa0'/ }"
name="Plumb-$WT_ID $device_type"
existing="$(xcrun simctl list devices -j | python3 -c '
import json, sys
name = sys.argv[1]
for devices in json.load(sys.stdin)["devices"].values():
    for d in devices:
        if d["name"] == name and d.get("isAvailable", True):
            print(d["udid"]); raise SystemExit
' "$name")"
if [ -n "$existing" ]; then echo "$existing"; exit 0; fi
# Newest available runtime whose name starts with the pinned prefix; fall back to the newest iOS runtime.
runtime="$(xcrun simctl list runtimes -j | python3 -c '
import json, sys
prefix = sys.argv[1]
rt = [r for r in json.load(sys.stdin)["runtimes"] if r.get("isAvailable") and r["name"].startswith("iOS")]
pick = [r for r in rt if r["name"].startswith(prefix)] or rt
pick.sort(key=lambda r: [int(x) for x in r["version"].split(".")])
print(pick[-1]["identifier"])
' "$runtime_prefix")"
# Device type id: exact pinned name, else the newest "<family> Pro" type.
type_id="$(xcrun simctl list devicetypes -j | python3 -c '
import json, sys
want = sys.argv[1]
types = json.load(sys.stdin)["devicetypes"]
exact = [t for t in types if t["name"] == want]
if exact: print(exact[0]["identifier"]); raise SystemExit
family = "iPad Pro" if "iPad" in want else "iPhone"
c = [t for t in types if t["name"].startswith(family) and "Pro" in t["name"]]
print(c[-1]["identifier"])
' "$device_type")"
xcrun simctl create "$name" "$type_id" "$runtime"
