#!/usr/bin/env python3
"""Answer key for Plumb findings. Read only: it only runs `plumb check --format json` and reads files.

  finding_key.py export --repo DIR --out findings.json
  finding_key.py report --findings findings.json --labels labels.json
  finding_key.py list   --labels labels.json          (the markdown table for design/finding-key.md)

A label is real (a person should act), wrong (the claim is false) or noise (true or harmless, not worth a
person's attention). Precision = real / all findings of the rule. Timing is not checked.
"""
import argparse, collections, json, subprocess, sys

SEV = ["critical", "high", "medium", "low", "info"]

def key(f):
    """Stable across runs: finding ids change when content hashes change, these parts do not."""
    ev = (f.get("strongest_evidence", {}).get("evidence") or [{}])[0]
    path = (f.get("subject") or {}).get("path") or ev.get("path", "")
    line = f.get("line") or ev.get("line_start") or 0
    return f"{f['rule_id']}|{path}|{line}|{f['title']}"

def load(path, field, what):
    """Read a JSON file and return its `field` object, or stop with one plain sentence."""
    try:
        with open(path) as fh:
            d = json.load(fh)
    except OSError as e:
        sys.exit(f"Can't read the {what} file {path}: {e.strerror or e}.")
    except ValueError:
        sys.exit(f"The {what} file {path} isn't valid JSON. Make it again with the export command.")
    if not isinstance(d, dict) or not isinstance(d.get(field), (list, dict)):
        sys.exit(f"The {what} file {path} has no \"{field}\" list. Check it is the right file.")
    return d[field]

def export(a):
    r = subprocess.run(["plumb", "check", "--repo", a.repo, "--format", "json", "--fail-on", "never"],
                       capture_output=True, text=True, timeout=a.timeout)
    if r.returncode != 0:
        sys.exit(f"plumb check failed: {r.stderr.strip() or r.stdout[:200]}")
    d = json.loads(r.stdout)
    out = {"repo": d.get("repo", a.repo), "findings": [
        {"key": key(f), "finding_id": f["finding_id"], "rule_id": f["rule_id"], "severity": f["severity"],
         "title": f["title"], "path": (f.get("subject") or {}).get("path", ""), "line": f.get("line"),
         "evidence_text": f.get("strongest_evidence", {}).get("text", ""),
         "evidence": f.get("strongest_evidence", {}).get("evidence", [])} for f in d["findings"]]}
    json.dump(out, open(a.out, "w"), indent=1)
    print(f"{len(out['findings'])} findings written to {a.out}")

def report(a):
    fs = load(a.findings, "findings", "findings")
    labels = load(a.labels, "labels", "labels")
    if not isinstance(fs, list) or not isinstance(labels, dict) or not all(
            isinstance(f, dict) and {"key", "rule_id", "severity"} <= f.keys() for f in fs):
        sys.exit("The findings or labels file isn't in the expected shape. Make the findings again with the export command.")
    by_rule = collections.defaultdict(collections.Counter)
    by_sev = collections.defaultdict(collections.Counter)
    unl = 0
    for f in fs:
        l = labels.get(f["key"])
        if not l: unl += 1; continue
        by_rule[f["rule_id"]][l["label"]] += 1
        by_sev[f["severity"]][l["label"]] += 1
    def table(title, rows, order):
        print(f"\n{title:<38}{'n':>5}{'real':>6}{'wrong':>7}{'noise':>7}{'precision':>11}")
        for k in order:
            if k not in rows: continue
            c = rows[k]; n = sum(c.values())
            print(f"{k:<38}{n:>5}{c['real']:>6}{c['wrong']:>7}{c['noise']:>7}{100*c['real']/n:>10.0f}%"
                  + ("   below 90%" if c['real']/n < .9 else ""))
        t = collections.Counter(); [t.update(c) for c in rows.values()]
        n = sum(t.values())
        if n: print(f"{'all':<38}{n:>5}{t['real']:>6}{t['wrong']:>7}{t['noise']:>7}{100*t['real']/n:>10.0f}%")
    table("rule", by_rule, sorted(by_rule))
    table("severity", by_sev, SEV)
    print(f"\n{unl} finding(s) have no label" if unl else "\nevery finding is labelled")
    stale = set(labels) - {f["key"] for f in fs}
    if stale: print(f"{len(stale)} label(s) match no current finding (fixed or renamed)")

def listing(a):
    labels = load(a.labels, "labels", "labels")
    rows = collections.defaultdict(list)
    for k, l in labels.items():
        rows[k.split("|")[0]].append((k, l))
    for rule in sorted(rows):
        print(f"\n### {rule} ({len(rows[rule])})\n\n| Finding | Label | Reason | PO check |\n|---|---|---|---|")
        for k, l in sorted(rows[rule]):
            _, p, ln, t = k.split("|", 3)
            print(f"| {t} ({p}:{ln}) | {l['label']} | {l['reason']} | {'check' if l.get('spotcheck') else ''} |".replace("\n", " "))

p = argparse.ArgumentParser(); s = p.add_subparsers(dest="c", required=True)
e = s.add_parser("export"); e.add_argument("--repo", required=True); e.add_argument("--out", required=True)
e.add_argument("--timeout", type=int, default=300); e.set_defaults(f=export)
r = s.add_parser("report"); r.add_argument("--findings", required=True); r.add_argument("--labels", required=True); r.set_defaults(f=report)
l = s.add_parser("list"); l.add_argument("--labels", required=True); l.set_defaults(f=listing)
a = p.parse_args(); a.f(a)
