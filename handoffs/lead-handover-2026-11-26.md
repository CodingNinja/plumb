# Lead handover: 2026-11-26, swarm paused for a VS Code restart

For the next lead session. Read this, then `PROGRESS.md`, then follow "Resume". The previous handover
(`handoffs/lead-handover-2026-11-25.md`) is superseded; its kit and rules sections still apply.

## Where things stand

Tags: `m0 m0b m0c m1 m2-go m3a m3b m6a`. AM1 overrides APP_DESIGN. v1 is the **funding-round app**: build lean
and demonstrable, defer over-engineering to v2 (`design/plans/V1-SCOPE-AUDIT.md`, the PO decisions in
`decisions/po-approvals-2026-11-26.md` and `decisions/po-approvals-2026-11-26b.md`).

| Plan | State | Run when paused |
| --- | --- | --- |
| M4 engines I (`design/plans/M4.json`, trimmed by lead-41) | ~5/34 landed | `wf_3eec2eaa-cc4` |
| MP daemon serves real data (`design/plans/MP.json`, 18 tasks; dogfood acceptance added) | ~1/18 landed | `wf_7ed4604a-ae8` |
| M6b reader | 28/30; m6b-28 (Reader UI suites + goldens) paused for the UI hold, then m6b-29 acceptance | ended PAUSED |
| M7a2 Today UI | 5/8; m7a2-06 paused for the UI hold, then -07 screenshots, -08 acceptance | ended PAUSED |
| M8a "agents ask Plumb" dogfood slice | being planned by lead-46 (`design/plans/M8a.json`) | not launched |
| M5 | planned; launches when its M4 prerequisites land (see M5.json notes) | not launched |

Funding-demo order: M4 → M5 (+MP alongside) → M7b → M7c → M8 core (+M8a early) → M9 (rich on-device AI, Apple
Foundation Models) → M13 #1 Refusal Report → demo hardening. **No iPhone work until after v1.0** (iOS out of task
gates). M7b, M7c, M8, M9 need plans (follow PLANNING-BRIEF.md "v1 lean rules").

## Resume (in this order)

1. `cd /Users/davidmann/www/markdown-doc-app && tools/agents/tell --resume` (clears the pause), then
   `tools/agents/status`.
2. Helpers (all `run_in_background` Bash):
   - `tools/agents/board --no-open` (board on http://127.0.0.1:8765);
   - `caffeinate -is`;
   - `~/plumb-scratch/reap-zombies.sh --loop 1200` (PO-authorised; it skips GUI apps, job supervisors and main-checkout runs);
   - `~/plumb-scratch/watch-asks2.sh` (exits on each new agent question or board block: answer it, then restart it).
3. UI hold: the PO uses the Mac in the evening. If it is before the hold time the PO last gave (03:00 on
   2026-11-26), run `~/plumb-scratch/ui-hold.sh <epoch>` until then; otherwise UI tests may run.
4. Relaunch each plan. Use `tools/agents/embed-plan design/plans/<P>.json`, then launch the Workflow tool with
   `scriptPath .build/runs/<P>.workflow.js` and args from `tools/agents/resume-args design/plans/<P>.json 2`. Plans:
   - M4;
   - MP (the runner now holds tasks whose `externalDeps` have not landed and reports them WAITING: relaunch MP as M4/M5 land);
   - M6b and M7a2, when UI tests are allowed;
   - M8a once lead-46 has landed it;
   - M5 once its M4 prerequisites land.
5. When M6b and M7a2 finish: run the verifier output check, tag `m6b` and `m7a`, and update PROGRESS.

## Rules in force (all in design/steward/lessons.md, README, memory)

- Never wait in a loop: use `tools/agents/job` (rule 13 of the README).
- Heavy test commands go through `tools/agents/slot` (2 machine-wide slots).
- `task-land` retries a failed gate once by itself.
- **Timing checks only warn**, everywhere (lessons 13): `PERF-WARN` lines plus `.build/perf-warnings.jsonl`; one
  perf pass in M12. Tell the PO a one-line count when there are any.
- **Packs and graph stay pluggable** (lessons 14, architecture-seams §G 51-58, now AM1 §12).
- **Best practice before asking the PO** (lessons 11): settle questions by HIG, Mail, Finder and the standards; ask
  only real product choices.
- Never edit APP_DESIGN.md or AM1 without the PO's approval. Never run `make approve-golden`. Never push.
- Notify the PO with `terminal-notifier` for questions, milestone finish/fail/stop and needed actions.
- Status replies include the workflow-progress image.

## Open backlog (lead's own list, ~/plumb-scratch/lead-backlog.md)

- **FIRST: "Ask anything" stays in v1 (PO 2026-11-26).** lead-44 left the open Ask box and hybrid search as M13 #4
  (after funding). The PO says they stay in v1. Write it up properly in the spec and plans (see the follow-up in
  `decisions/po-approvals-2026-11-26b.md`).
- **Plans after lead-44:** drop m5-24 (decay) from M5.json; keep the deferred MCP tools, hooks and `plumb auth` out of
  the M8/M9 plans; take iOS targets out of land gates in the Makefile. Spec line numbers moved by ~160, so grep headings.

- **a11y task:** fix the issues m7a2-06's audits found (roles on combined rows, the "Drifting, Drifting" chip, contrast on the
  selected session row, missing actions on the scope pill menus). Then remove the XCTExpectFailure wrappers.
- **`make approve-golden`:** build it properly (today it only prints "humans only"), plus a one-page review for
  the PO, before the first goldens (m6b-28, m7a2-07) are due.
- **Menu bar extra not required:** (approved spec §4.8–4.10) Pause/Resume in the Repository and Dock menus, reopen
  always shows a window, Settings "Show in menu bar". Build it after m7a2-06 lands.
- **Strict-mode leftovers:** lessons rule 9 wording, tools/agents README and `quiet` text, Makefile `perf-m5` text,
  `design/plans/M1.workflow.js`, and a superseded note in decisions/m6b-05. They should all say "warn only, M12 pass".
- **APP_DESIGN §4.4:** the sidebar diagram should follow the display order (covered by approval item 1).
- **`schema/sql/index.sql` spec copy:** check whether it needs the lead-38 indexes.
- **Dogfood:** when MP phase A and M8a land, give the PO the `claude mcp add` command and add a README note telling
  agents to use the plumb tools first.

Done since the last handover:
- the SIGSEGV fix (lead-29);
- Package.resolved (lead-31);
- lessons 13 (lead-34);
- M3b tagged after lead-35 fixed the Sandbox fixture leak.
