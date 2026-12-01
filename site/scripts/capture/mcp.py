#!/usr/bin/env python3
"""mcp.py <plumb> <socket> list | <tool> '<json args>': one call to `plumb mcp` over stdio, as an agent makes it."""
import json, subprocess, sys
plumb, sock, tool = sys.argv[1], sys.argv[2], sys.argv[3]
args = json.loads(sys.argv[4]) if len(sys.argv) > 4 else {}
p = subprocess.Popen([plumb, "--socket", sock, "mcp"], stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
def send(m): p.stdin.write(json.dumps(m) + "\n"); p.stdin.flush()
def read(i):
    while True:
        line = p.stdout.readline()
        if not line: sys.exit("plumb mcp closed")
        m = json.loads(line)
        if m.get("id") == i: return m
send({"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {"protocolVersion": "2025-06-18", "capabilities": {}, "clientInfo": {"name": "capture", "version": "1"}}})
read(1)
send({"jsonrpc": "2.0", "method": "notifications/initialized"})
if tool == "list":
    send({"jsonrpc": "2.0", "id": 2, "method": "tools/list"})
    for t in read(2)["result"]["tools"]:
        print(t["name"], "|", (t.get("description") or "")[:150].replace("\n", " "), "|", list((t.get("inputSchema") or {}).get("properties", {}).keys()))
else:
    send({"jsonrpc": "2.0", "id": 2, "method": "tools/call", "params": {"name": tool, "arguments": args}})
    r = read(2)
    if "error" in r: print("ERROR", json.dumps(r["error"]))
    else:
        for c in r["result"].get("content", []): print(c.get("text", c))
p.stdin.close(); p.terminate()
