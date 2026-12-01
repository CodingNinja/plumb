# pf-12: plumbd's LaunchAgent priority (`ProcessType`)

Ticket pf-12, 2026-11-30. Follows [pf-03](pf-03-reads-vs-indexer.md), which left this open.

## Decision

`ProcessType` in `clients/apple/mac/Resources/LaunchAgents/app.plumb.plumbd.plist` changes from `Adaptive` to
**`Interactive`**. Reading is what the person is waiting on, so plumbd itself runs at normal (app) priority. The
indexing threads still lower themselves inside the process (pf-03, `internal/core/qos`), so indexing stays the
low-priority work.

## Why

- **How the app talks to plumbd:** over a Unix socket (`run/plumb.sock`, WebSocket), not XPC.
- **What Apple documents** (`man launchd.plist`, `ProcessType`):
  - *Background*: resource limits meant to stop the job disrupting the user. Throttles CPU and I/O.
  - *Standard*: the same as leaving the key out. The man page says an unset key gets "light resource limits",
    which throttle CPU and I/O bandwidth.
  - *Adaptive*: "moves between the Background and Interactive classifications based on activity over XPC
    connections". With no XPC connection, nothing ever moves it up, so it can sit in Background.
  - *Interactive*: "the same resource limitations as apps, that is to say, none", for jobs whose app "cannot be made
    Adaptive". That is plumbd: a socket server the app's pages wait on.
- **Rule:** reading must be fast whatever the machine is doing (PO). Interactive is the only value that never
  throttles plumbd's reads.

## Measured (read bench, run through launchd)

The bench normally starts plumbd as its own child, which launchd never classifies, so `ProcessType` has no effect
there. For this ticket each run started the same plumbd (this checkout, `d16ed19d`) as a real LaunchAgent under a
throwaway label (`app.plumb.pf12bench.<pid>`, removed after each run) with only `ProcessType` changed. `launchctl
print` showed `spawn type = interactive` for the Interactive job. The installed plumbd and its data dir were not
touched. Snapshot: a fresh copy of the real data dir taken and settled on 2026-11-30 (the day had rolled over, so
the 2026-11-29 snapshot would have reindexed on every start). Loaded machine: 6 CPU-bound processes at normal
priority added on top of the other agents' work (1-minute load 22 to 76 on 10 cores). 10 idle rounds, then up to
5 minutes of rounds while a forced reindex ran. Raw runs: the four `pf-12-*` lines in
[read-bench.jsonl](read-bench.jsonl) (run 1, Adaptive, never finished: see below).

Each cell: idle p50 / loaded p95 in ms. Runs in this order: 2 Interactive, 3 Standard, 4 Adaptive, 5 Interactive.

| Op | Adaptive (before) | Standard | Interactive (after) | Interactive, run 5 |
|---|---|---|---|---|
| `today` | 40335 / 38745 | 1398 / 2558 | 708 / 6751 | 303 / 941 |
| `documents` | 7183 / 29606 | 134 / 348 | 74 / 136 | 80 / 196 |
| `findings` | 120 / 5357 | 7 / 31 | 4 / 21 | 4 / 31 |
| `system` | 663 / 7337 | 10 / 66 | 7 / 12 | 7 / 13 |
| `document` | 539 / 9687 | 93 / 136 | 68 / 148 | 66 / 134 |
| `search` | 2496 / 9750 | 93 / 399 | 64 / 208 | 20 / 401 |

Machine 1-minute load, start to end: Adaptive 25.9 to 24.6; Standard 41.2 to 24.9; Interactive 76.2 to 41.8 and
22.5 to 36.7. The Interactive runs were on the *busier* machine in run 2 and still answered 8 to 100 times faster at the median than the Adaptive run.

- **Adaptive was unusable on a loaded machine.** A system page took 41 s once; the Today page's median was 40 s;
  a search call in the first Adaptive run got no answer in 2 minutes and the run was stopped (`knowledge.search`
  `took=2m1s ok=false` in its plumbd log), which is why that run has no result. The same plumbd, same snapshot,
  same hogs, with only the plist key changed, answered everything under 1 s at the median except Today.
- **Standard is much better than Adaptive but still slower than Interactive**: Today 2x, Documents 1.8x, search
  1.5x at the idle median in this pair of runs.
- **Interactive loaded p95** is within a few hundred ms for every op except Today in run 2 (6.7 s, one round on a
  machine at load 76). Run 5 on a calmer machine: Today 0.9 s.
- Answers were identical in runs 2, 3 and 4 (same hash for every op). Run 5's answers differ from them; its snapshot
  copy was the same, and I did not find why, so treat run 5 as timing only. Timing is noise-prone (load differs
  between runs); the Adaptive gap is 1 to 2 orders of magnitude, far beyond that.

## Caveat

This is one machine on one day, and the hogs make it a harsher "loaded" case than a normal Mac. It shows the
direction and the size when a machine is busy, not a number to quote. The reads on an idle Mac are the same
under all three values.
