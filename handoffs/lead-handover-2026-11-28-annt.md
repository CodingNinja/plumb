# Handover: annotations, notifications, agent sessions and Session review (2026-11-28)

Written for: the next conductor (or the PO) picking up after session markdown-doc-app-66 closes.

## 1. What was asked, and the state now

The PO asked for "the annotations work, also notifications, end to end, with an agent swarm", then for "the agent
session feature" (PO chose sessions + receipts **and** Session review, decisions/0006). **All four are built and on
master:** 48 tickets landed (an-00..09, nt-01..06, as-00..07, sr-01..06, fp-14, fp-45a/b, fp-68, t-02..t-12, t-16).
QA passed milestones AN, NT and SR. Nothing of ours is building.

Open, not ours to build now:
- **as-12** (held): re-run the findings/agents package tests on a quiet machine. Belongs to the performance pass.
  `swairm ticket unhold as-12` when the machine is quiet.
- **t-13, t-14, t-15** (menu bar / unavailable-pane copy bugs found in review): adopted by the fp conductor
  (markdown-doc-app-1e) because they share files with fp-23c/23e/24a/30c/60f.
- **m7a2-08** (held, abandoned since 2026-11-27, 3 unlanded commits on its branch): PO's call to keep or cancel.
- **PO review:** `decisions/fp-27c-keys.md`, a spec deviation the monitor approved (which later docs count for
  claim escalation). Not part of this build, flagged on the PO's behalf.

## 2. What the PO can try (after `make install`)

- Settings › Annotations: where judgments live; Export to Repository with a diff preview (writes
  `.plumb/annotations.json`, consent recorded); scope rules and refutations with Revoke; judgments waiting for their
  document; Export / Import Ledger (JSON Lines, a file path, the daemon reads/writes it).
- Remove and re-add a repository: judgments come back (decisions/0001).
- Settings › Notifications: master switch tied to macOS permission, summary time, "only when something changed",
  three alert kinds, caps promise, per-repository mute. The daemon serves `notifications` and `agents.activity`
  and applies the §4.12 caps (decisions/0002).
- Agents › Sessions: full receipts (how detected: hooks / MCP / inferred with reason; docs created/changed/deleted;
  documentation gate; could-not-verify; submissions). Session receipts on Today.
- Session review: Repository › Review Agent Session…, drop a `.jsonl` on the window, or Review on a session; belief
  trace ("why did it decide this", ⌘D). CLI: `plumb review-session <file.jsonl>`, `plumb annotations export|import`,
  `plumb ledger export|import`.
- Not verified: real macOS notification delivery from the installed app (needs a real trigger; summary at 09:00).

## 3. Decisions made in this build

0001 re-add keeps judgments · 0002 notification settings live in the daemon · 0003 `.plumb/annotations.json` is an
overlay read at derivation, ledger wins · 0006 agent sessions + Session review now (PO) · 0008 basic high-level tests
while building, deep tests after (PO, applies to every agent; also in `swairm.json` brief_common).
Contract change answered in-flight: ledger export/import take a file path, not inline JSON (1 MiB frame cap).

## 4. How the swarm ran (for the next conductor)

- Kit: global `swairm` (this repo migrated off `tools/agents`, which now holds forwarders only). Rounds use
  `.workflows/marathon.js` (`swairm workflow install` after kit changes) with
  `args: {"ready": true, "max": 45, "maxBuilders": 2, "include": [...], "label": "...", "strictDeps": "wait"}`.
  Two conductors share this repo, so always pass `include`.
- `swairm checkin` at every wake-up; act on each ATTENTION.
- On call: a Sonnet monitor agent sat on `swairm oncall pm` and auto-solved questions (scope grants via
  `swairm grant`, descopes for pre-existing reds and load-only timeouts). **When this session closes the monitor
  stops and nobody is pm on call**; 1e runs senior, git and architect on-call agents. A new conductor should start
  a pm monitor (memory: swarm-monitor-auto-solve) or ask 1e to.
- `swairm.json`: `land_gate` = `cd backend && go build ./...` (the default was the whole `make test` under the
  landing lock), `clean_on_land`, extreme tier capped at Opus, brief_common.
- Cost: roughly 9.5 M subagent tokens across 5 rounds plus two monitors; the machine load was 60-190 all day.
