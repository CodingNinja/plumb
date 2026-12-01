# Agents (M8): plan in two stages (lead, 2026-11-27)

Spec: APP_DESIGN §12 (MCP §12.2, CLI §12.5, contract §12.6, hooks §12.7, sessions §12.8, instruction files §12.9).
Built so far (M8a, docs/dogfood-mcp.md): `plumb mcp` with three read tools (`search`, `get_document`,
`list_decision_docs`), `.mcp.json` in this repo, `make dogfood-up/status/down` (a `job`, not a login item),
`plumb-hook` skeleton (SessionStart prints the pre-rendered briefing that the briefing engine writes to
`run/briefing/`; other events append to a spool), and the bridge listing tools once at start.
Not built: no daemon reads the spool (no writer of `agent_sessions` / `session_file_touches` outside the demo), no
receipts from real sessions, no CLI beyond `plumb mcp`/`version`, eight of the nine core read tools, every write tool.
State today: the dogfood daemon is not running (`plumbd is not reachable`), so our sessions get nothing.

## Stage 1: Plumb builds Plumb (MVP)

**Goal:** every Claude Code session in this repository, the lead's and every builder's in a worktree, uses Plumb
by default, and we see what each one did. Each piece is the basic version that just works, so we can improve it
while we use it. Plain, small, reliable; no settings UI, no installers for other people, no other agent tools.

**Done when (dogfood acceptance, warn-only timings):**
1. After a login or reboot, the daemon is already up for this repository and its active worktrees. Nobody runs
   `make dogfood-up` by hand.
2. A new Claude Code session in the main checkout or a worktree prints a short Plumb briefing at start (under
   ~300 ms) and has the Plumb tools listed, even if the daemon came up after the session started.
3. Agents can ask, and get answers in about a second:
   - what docs cover these files
   - what was decided about X
   - has this been decided or rejected before
   - which doc is the source of truth for X
   - what docs does my change affect
   - give me the context for this area
4. When a session ends, Plumb knows the files it read and wrote and which docs those changes affect. The app shows
   that as a receipt in Today and in a simple Agents list.
5. Our own briefs (b2-common.md, tools/agents/README.md, CLAUDE.md) tell agents to use the tools, and they do.

| # | Task | What (MVP) | Size | Needs |
|---|---|---|---|---|
| ag-01 | Always-on dogfood daemon | `make dogfood-up` installs a per-user LaunchAgent (KeepAlive, logs to `~/.plumb-dogfood/logs`), `dogfood-down` removes it. Indexes main + active worktrees only (indexing plan option B). The bridge lists the core tools statically and connects to the daemon per call, so a session started before the daemon still works. `plumb status` (daemon up? index ready? which snapshot answers for this cwd?). | S-M | ix-02 decision for B (or a dogfood flag) |
| ag-02 | Core read tools | `find_decisions` (M5 decision store), `check_prior_decisions` (lexical match against decisions, rejected options and ideas, with original reasoning), `docs_for_paths` (links/impact edges), `impact_of_changes` (working tree or range → impacted docs), `get_authoritative` (authority engine; simple), `get_context` (capsule: b2-24 is wiring the capsule reader into the daemon, so reuse it). Each is a thin `knowledge.*` op over existing engines plus golden transcripts. `before_create_doc` only if it is cheap (dups engine). | M-L (Opus) | b2-24 capsule reader |
| ag-03 | Hooks + sessions | `plumb-hook`: SessionStart briefing (exists; check it is short and useful for this repo), PostToolUse (Read/Write/Edit → spool path + blob), SessionEnd (spool end + HEAD), Stop (non-blocking: one daemon call, and if source changed with impacted docs, print a one-line reminder via `systemMessage`; never block). Daemon ingests the spool into `activity.sqlite` (`agent_sessions`, `session_file_touches`), with session ↔ worktree resolved from cwd. Install for this repo by writing `.claude/settings.local.json` (lead does it once; `plumb hooks install` with a diff preview comes in stage 2). | M | ag-01 |
| ag-04 | Receipts + Agents list | Receipt per ended session: files read/written, docs touched, impacted docs not updated, MCP tools called. Feed Today's existing session-receipt card from real sessions. Agents screen MVP: live sessions (`agents.activity` topic) + recent sessions with their receipts (Table + detail). Award bar applies. | M | ag-03 |
| ag-05 | CLI basics | `plumb status`, `search`, `doc`, `decisions`, `docs-for`, `impact` (text + `--json`), thin wrappers over the same ops. Useful for agent briefs, scripts and the lead. | S | ag-02 for docs-for/impact |
| ag-06 | Use it ourselves (lead) | Add the "Documentation index (Plumb)" snippet (§12.9) and tool-use rules to CLAUDE.md, tools/agents/README.md and ~/plumb-scratch/b2-common.md: search → outline → section instead of reading big specs; `check_prior_decisions` / `find_decisions` before deciding; `impact_of_changes` before reporting READY. Approve the project MCP server. Then a week of use → stage-1 follow-ups list. | S | ag-01..03 |

**Order:** ag-01 first, because it is the blocker. Then ag-02 and ag-03 in parallel (different code: service/knowledge
ops vs hook/activity). ag-05 rides along with ag-02. ag-04 comes after ag-03. ag-06 is done by the lead as soon as
ag-01 and ag-02 land. That is at most two builders at once, fitting in beside the current UI work.
**Rules:** quality bar for the Agents screen and receipts; scale rule (spool ingestion batched, no per-event
process; hooks always fail open with timeouts as the spec says); hooks never write to the repository.

## Stage 2: everything else in Agents (§12)

- **Write tools and review queue (§12.2.2, §12.6):**
  - `propose_change`, `register_decision`, `supersede` and `report_session`
  - `ledger.proposals` → Today "Proposal" items with Apply, Copy patch, Accept, Reject (with a reason) and Defer
  - reconciliation, and outdated/expired proposals
- **Extended tools (v1):** `get_agent_instructions`, `check_freshness` and `get_history`. Then MCP resources
  (`plumb://capsule/…`, `plumb://doc/…`), access per repo (read + propose / read only / hidden) and rate limits.
- **Sessions in full (§12.8):**
  - said-vs-git reconciliation in receipts
  - the quality gate per turn, with strict Stop mode as an opt-in
  - inferred sessions from commit trailers, branch prefixes and write bursts
  - MCP-only sessions taken from `clientInfo`
- **Install and manage:**
  - `plumb hooks install|uninstall` with a diff preview
  - `~/.local/bin` symlinks
  - `plumb doctor` and `plumb integrations list|remove`
  - Settings › Agents & API pane (Install command, Connect… snippets for Claude Code, Cursor and Codex)
  - the Remove Plumb integrations… sheet
- **CI:** `plumb check` (headless, `--base`, only new findings, text/json/sarif/github), the opt-in pre-push hook, and
  the generated GitHub workflow (`plumb check` is ship-if-green #8).
- **Agents screen in full (§4.5.13):** Contract and Connections tabs.
- **Not in stage 2:**
  - Later or separate: Session review (M13 Should), `explain_constraint` and `why-no` (Refusal Report),
    `what-if` impact simulation.
  - v1.1: the PreToolUse duplicate guard, SubagentStart/Stop, the HTTP API with `plumb auth`, and the extended tools
    marked v1.1.

## Open choices for the PO
- None needed for stage 1, other than the indexing option (B is assumed for the dogfood daemon). Stage-2 order
  is decided after a week of stage-1 use.
