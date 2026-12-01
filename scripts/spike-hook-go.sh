#!/usr/bin/env bash
# V57 (AM1 section 10): builds the Go plumb-hook and times 500 cold invocations per event fixture. Gates: PostToolUse/Stop p95 < 30 ms, SessionStart p95 < 50 ms.
# PreToolUse is timed twice: with plumbd not running (connect fails, fails open) and with plumbd serving the socket.
# Run on an idle machine; the script prints the load average so the numbers can be judged.
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p .build/logs .build/bin
GO=(env -u CGO_CFLAGS -u CGO_CPPFLAGS -u CGO_CXXFLAGS -u CGO_LDFLAGS GOTOOLCHAIN=auto go -C backend)
echo "+ go build plumb-hook plumbd"
"${GO[@]}" build -trimpath -ldflags="-s -w" -o ../.build/bin/plumb-hook ./cmd/plumb-hook
"${GO[@]}" build -trimpath -o ../.build/bin/plumbd ./cmd/plumbd
HOOK="$PWD/.build/bin/plumb-hook"
export PLUMB_DATA_DIR="$PWD/.build/spike-data-go"; rm -rf "$PLUMB_DATA_DIR"; mkdir -p "$PLUMB_DATA_DIR/run/briefing"
ls -l "$HOOK" | awk '{print "binary: " $5 " bytes"}'
# A repo root, its briefing, and the roots.json the app would write.
REPO="$PWD/.build/spike-data-go/repo"; mkdir -p "$REPO"; REPO="$(cd "$REPO" && pwd -P)"
cat > "$PLUMB_DATA_DIR/run/briefing/spike@abc123.txt" <<'TXT'
Plumb index for spike@main (abc123, 2 min old). Sources of truth: docs/architecture/OVERVIEW.md. Before changing a subsystem call plumb get_context.
TXT
printf '{"%s":"spike@abc123.txt"}' "$REPO" > "$PLUMB_DATA_DIR/run/briefing/roots.json"
# plumbd's socket path must stay under the 104-byte macOS limit: use a short data dir for the daemon.
DAEMON_DIR="$(mktemp -d /tmp/pls.XXXXXX)"
trap 'rm -rf "$DAEMON_DIR"' EXIT
python3 - "$HOOK" "$REPO" "$DAEMON_DIR" "$PWD/.build/bin/plumbd" <<'PY'
import json, os, pathlib, platform, subprocess, sys, time
hook, repo, daemon_dir, plumbd = sys.argv[1:5]
data = os.environ["PLUMB_DATA_DIR"]
chip = subprocess.run(["sysctl", "-n", "machdep.cpu.brand_string"], capture_output=True, text=True).stdout.strip()
print(f"machine: {chip}, {platform.system()} {platform.release()}, load average {os.getloadavg()}")

def payload(name):
    p = json.loads(pathlib.Path(f"scripts/spike/hook-events/{name}.json").read_text())
    p["cwd"] = repo
    return json.dumps(p).encode()

def measure(label, name, gate, env):
    body = payload(name)
    for _ in range(20):
        subprocess.run([hook], input=body, stdout=subprocess.DEVNULL, env=env)
    times = []
    for _ in range(500):
        t = time.perf_counter()
        r = subprocess.run([hook], input=body, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, env=env)
        times.append((time.perf_counter() - t) * 1000)
        assert r.returncode == 0
    times.sort()
    p50, p95 = times[250], times[int(len(times) * 0.95)]
    ok = p95 < gate
    print(f"{label:24s} p50 {p50:5.1f} ms  p95 {p95:5.1f} ms  (gate < {gate} ms)  {'ok' if ok else 'FAIL'}")
    return ok

env = dict(os.environ)
ok = True
out = subprocess.run([hook], input=payload("SessionStart"), capture_output=True, env=env).stdout.decode()
assert "additionalContext" in out, f"SessionStart printed no briefing: {out!r}"
for name, gate in {"PostToolUse": 30, "Stop": 30, "SessionStart": 50}.items():
    ok &= measure(name, name, gate, env)
ok &= measure("PreToolUse (daemon down)", "PreToolUse", 30, env)
# Now with plumbd serving: the hook's one request is a real hello plus a ping over the socket.
env["PLUMB_DATA_DIR"] = daemon_dir
d = subprocess.Popen([plumbd, "-data", daemon_dir], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
sock = pathlib.Path(daemon_dir) / "run" / "plumb.sock"
for _ in range(200):
    if sock.exists(): break
    time.sleep(0.05)
assert sock.exists(), "plumbd did not start"
try:
    ok &= measure("PreToolUse (daemon up)", "PreToolUse", 30, env)
finally:
    d.terminate(); d.wait()
sys.exit(0 if ok else 1)
PY
