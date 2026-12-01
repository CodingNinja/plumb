#!/usr/bin/env python3
"""Summarises the traces tools/perf/app/trace.sh records (pf-10).

For each trace (an all-process recording; the app's pid is in <trace stem>.pid) it prints and returns:
  - every main-thread hang Instruments' Hangs instrument saw in the app (potential-hangs), with its length;
  - the app's os_signpost intervals (subsystem app.plumb.*): count, p50 and max per name;
  - with the Time Profiler: the heaviest frames on the app's main thread inside each hang (app frames first),
    which is where to look for the cause.
--json <file> also writes the summary as JSON (design/perf/app-pf-10-*.json).
"""
import argparse
import json
import os
import re
import subprocess
import sys
import xml.etree.ElementTree as ET
from collections import Counter, defaultdict

HANG_MS = 100  # the acceptance line: no main-thread hang over 100 ms
SUBSYSTEM_PREFIX = "app.plumb"


def export(trace, schema):
    xpath = f'/trace-toc/run[@number="1"]/data/table[@schema="{schema}"]'
    out = subprocess.run(["xcrun", "xctrace", "export", "--input", trace, "--xpath", xpath],
                         check=True, capture_output=True).stdout
    return out


def rows(xml_bytes):
    """Yields each row as a list of resolved elements, in column order. xctrace writes a value once with id= and
    later as ref=; this resolves refs (nested ones too) to the first element."""
    seen = {}
    root = ET.fromstring(xml_bytes)
    node = root.find("node")
    if node is None:
        return
    cols = [c.findtext("mnemonic") for c in node.find("schema").findall("col")]

    def remember(el):
        for sub in el.iter():
            if "id" in sub.attrib:
                seen[sub.attrib["id"]] = sub

    def resolve(el):
        ref = el.attrib.get("ref")
        return seen.get(ref, el) if ref else el

    for row in node.findall("row"):
        remember(row)
        values = {}
        for col, el in zip(cols, list(row)):
            values[col] = resolve(el)
        yield values, resolve


def pid_of(el, resolve):
    if el is None:
        return None
    el = resolve(el)
    pid = el.find("pid")
    if pid is not None:
        pid = resolve(pid)
        try:
            return int(pid.text)
        except (TypeError, ValueError):
            pass
    m = re.search(r"\((\d+)\)", el.attrib.get("fmt", ""))
    return int(m.group(1)) if m else None


def is_main(thread, resolve):
    fmt = resolve(thread).attrib.get("fmt", "") if thread is not None else ""
    return fmt.startswith("Main Thread")


def ns(el):
    return int(el.text) if el is not None and el.text else 0


def hangs(trace, pid):
    out = []
    for v, resolve in rows(export(trace, "potential-hangs")):
        if pid_of(v.get("process"), resolve) != pid:
            continue
        out.append({
            "start_ms": round(ns(v["start"]) / 1e6, 1),
            "ms": round(ns(v["duration"]) / 1e6, 1),
            "type": v["hang-type"].attrib.get("fmt", ""),
        })
    return out


def signposts(trace, pid):
    by = defaultdict(list)
    for v, resolve in rows(export(trace, "os-signpost-interval")):
        sub = v.get("subsystem")
        if sub is None or not (sub.attrib.get("fmt", "") or "").startswith(SUBSYSTEM_PREFIX):
            continue
        if pid_of(v.get("process"), resolve) != pid:
            continue
        name = v["name"].attrib.get("fmt", "")
        by[name].append({"start_ms": round(ns(v["start"]) / 1e6, 1), "ms": round(ns(v["duration"]) / 1e6, 2),
                         "main": is_main(v.get("start-thread"), resolve)})
    out = {}
    for name, items in sorted(by.items()):
        times = sorted(i["ms"] for i in items)
        out[name] = {"count": len(times), "p50_ms": times[len(times) // 2], "max_ms": times[-1],
                     "first_start_ms": min(i["start_ms"] for i in items),
                     "on_main": sum(1 for i in items if i["main"])}
    return out


SYSTEM_BINARIES = re.compile(r"^(libsystem|libdispatch|libobjc|CoreFoundation|Foundation|AppKit|SwiftUI|SwiftUICore|"
                             r"AttributeGraph|HIToolbox|CoreGraphics|QuartzCore|libswift|dyld|CoreText|UIFoundation|"
                             r"libxpc|CFNetwork|Combine|Observation|CoreData|libc\+\+)", re.I)


def profile(trace, pid, windows):
    """Main-thread samples of `pid` inside the hang windows: inclusive counts per frame, app frames and all."""
    if not windows:
        return None
    try:
        xml_bytes = export(trace, "time-profile")
    except subprocess.CalledProcessError:
        return None
    app, every, total = Counter(), Counter(), 0
    for v, resolve in rows(xml_bytes):
        t = ns(v.get("time"))
        if not any(a <= t <= b for a, b in windows):
            continue
        if pid_of(v.get("process"), resolve) != pid or not is_main(v.get("thread"), resolve):
            continue
        bt = v.get("stack")
        if bt is None:
            continue
        total += 1
        names = []
        bt = resolve(bt)
        inner = bt.find("backtrace") if bt.tag == "tagged-backtrace" else bt
        if inner is None:
            continue
        for fr in resolve(inner).findall("frame"):
            fr = resolve(fr)
            name = fr.attrib.get("name", "?")
            binary = fr.find("binary")
            bname = resolve(binary).attrib.get("name", "") if binary is not None else ""
            names.append((name, bname))
        for name, bname in dict.fromkeys(names):
            every[name] += 1
            if not SYSTEM_BINARIES.match(bname) and bname:
                app[f"{name} [{bname}]"] += 1
    return {"samples": total, "app_frames": app.most_common(25), "all_frames": every.most_common(25)}


def summarize(trace, label):
    stem = trace[:-len(".trace")] if trace.endswith(".trace") else trace
    page = os.path.basename(stem)[len(label) + 1:] if label else os.path.basename(stem)
    with open(stem + ".pid") as f:
        pid = int(f.read().strip())
    h = hangs(trace, pid)
    windows = [(int(x["start_ms"] * 1e6), int((x["start_ms"] + x["ms"]) * 1e6)) for x in h]
    return {"page": page, "pid": pid, "trace": trace, "hangs": h,
            "hangs_over_100ms": sum(1 for x in h if x["ms"] > HANG_MS),
            "longest_hang_ms": max((x["ms"] for x in h), default=0),
            "signposts": signposts(trace, pid), "hang_profile": profile(trace, pid, windows)}


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--label", default="")
    ap.add_argument("--json")
    ap.add_argument("traces", nargs="+")
    a = ap.parse_args()
    load = subprocess.run(["sysctl", "-n", "vm.loadavg"], capture_output=True, text=True).stdout.strip()
    cores = subprocess.run(["sysctl", "-n", "hw.ncpu"], capture_output=True, text=True).stdout.strip()
    result = {"label": a.label, "load_after": load, "cores": cores, "pages": []}
    worst = 0
    for t in a.traces:
        if not os.path.exists(t):
            print(f"{t}: missing")
            continue
        s = summarize(t, a.label)
        result["pages"].append(s)
        worst = max(worst, s["hangs_over_100ms"])
        print(f"== {a.label} {s['page']}: {len(s['hangs'])} hangs, {s['hangs_over_100ms']} over {HANG_MS} ms, "
              f"longest {s['longest_hang_ms']} ms")
        for x in s["hangs"]:
            print(f"   hang at {x['start_ms']} ms: {x['ms']} ms ({x['type']})")
        for name, sp in s["signposts"].items():
            print(f"   signpost {name}: n={sp['count']} p50={sp['p50_ms']} ms max={sp['max_ms']} ms "
                  f"first at {sp['first_start_ms']} ms, {sp['on_main']} on main")
        if s["hang_profile"]:
            print(f"   main thread in hangs: {s['hang_profile']['samples']} samples; app frames:")
            for name, n in s["hang_profile"]["app_frames"][:15]:
                print(f"      {n:6d}  {name}")
    print(f"load average {load} on {cores} cores")
    if a.json:
        with open(a.json, "w") as f:
            json.dump(result, f, indent=1)
    return 0


if __name__ == "__main__":
    sys.exit(main())
