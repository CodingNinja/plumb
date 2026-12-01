# Plumb backend audit: v1 promises not built or only stubbed (master, 2026-11-28)

Scope: backend/ (Go), protocol/plumb.v1, CLI, MCP, hooks. Read-only audit; `go build ./...` passes. Method: spec checklist
(APP_DESIGN §3.2/3.3, §10, §12, §13, §16 M8/M9, AM1, V1-SCOPE-AUDIT) against code, stub-marker grep, every t.Skip, protocol
catalogue (95 ops, 14 topics) vs handlers, MCP catalogue (`backend/internal/protocol/gen/mcp_tools.json`) vs §12.2.

Size: S under a day, M a few days, L a week or more. Impact = effect on a v1 user or the funding demo.

What is solid (checked, not listed below): 93 of 95 ops served by the real daemon (only `demo.changeFile` and `demo.reset`
are demo-only); all 100 rule ids in code cover the 42 the spec names except three (below); proposals (list/get/accept/
reject/defer/apply, 30-day expiry, outdated/observed_in_git, rate limits, 200 KB cap, supersede writes the human doc
override: `backend/internal/service/proposals/`); spool ingestion; hooks SessionStart/PostToolUse/Stop/SessionEnd;
FSEvents replay wired (`internal/daemon/live.go:176`); settings layers; AI queue/router/validator (m89-01); 13 core +
3 extended MCP tools exist; CLI reads (context, authoritative, docs-for, impact, history, freshness, instructions).

---

## 1. Missing v1 features

### 1.1 `plumb ledger export|import` and Settings > Annotations "Export/Import ledger" (no backend at all)
- Spec: §12.5 line 5457 ("move judgments to a new Mac, re-attaches via anchors"); §16 M8 row (line 5861) lists it; §6.10/line 2279;
  V1-SCOPE-AUDIT §4 hard gate "No data loss: ledger export and import"; M7c Settings row.
- Evidence: no `ledger` command in `backend/internal/cli/` (commands wired at `app.go:73-80`), no export/import op in
  `protocol/plumb.v1/openrpc.json`, no JSON Lines writer anywhere in `backend/internal` (grep "ledger export", "ExportLedger" = 0 hits).
- Size L. Impact HIGH (a promised no-data-loss path for judgments; a new Mac or reinstall loses human judgments unless Migration
  Assistant copies `ledger.sqlite`). Needs a protocol op (streamed), a Go exporter/importer with anchor re-attach and
  "newer judgment wins, conflicts listed", then CLI + the Settings buttons.

### 1.2 Secret scanner and `safety.secret_in_doc@1` (§13.4)
- Spec: §3.2 "Secrets in docs" (Should) and the Intelligence row "v1.0 ships the egress log (showing 0 bytes) and the secret
  scanner (used for doc findings)"; §13.2 line 5638; §13.4 line 5685; V1-SCOPE-AUDIT §4 "planted secrets stored redacted"; fixture
  `Fixtures/entropy-secrets` expects `secret_in_doc` x2 masked.
- Evidence: rule id absent from code (only `safety.agent_directed_text@1`, `internal/engines/safety/rules.go`); no
  `REDACTED`/AWS/GitHub-token patterns anywhere in `backend/internal` (non-test). Code comment `internal/indexer/query/refusal.go:71`
  says "secret masking is M13". Only a file-name guard exists (`internal/git/reposource/plain/source.go:279`, `.env`, `*.pem`).
- Consequence: a key pasted into a doc is shown in capsules, MCP `get_document`/`search` snippets and findings unmasked.
- Size M (engine + redaction applied at capsule/MCP/refusal-paste boundaries). Impact HIGH for the trust story (MCP hands
  agents raw doc text); MED for the demo.

### 1.3 Activity retention is never enforced (90 days)
- Spec: §9.6, §4.5.21 Privacy ("retention fixed at 90 days"), §13.1.
- Evidence: `ActivityLog.Prune` exists (`internal/store/records/activity/activity.go:70`, `schema/activity/prune.go`) but nothing
  outside tests calls it (grep `Prune(` in `internal/daemon`, `internal/service`, `cmd` = 0). `activity.sqlite` grows without bound.
  There is also no "Delete activity data" op.
- Size S (call from a daily daemon timer; add the op for the Privacy pane). Impact MED (disk growth, privacy promise).

### 1.4 `plumb index rebuild|stats|inspect [--dump-derived]` (the CLI dump that replaced the in-app Index Inspector)
- Spec: §12.5 line 5464; §15.3 #1 uses `plumb index inspect --dump-derived`; V1-SCOPE-AUDIT B10 defers the in-app Inspector
  *because* "the CLI dump covers it".
- Evidence: no `index` command; the dump exists only as test code (`internal/store/records/index/dump.go`, used by tests/invariant).
- Size S-M. Impact LOW-MED (support/debug, and it is the stated substitute for a deferred screen).

### 1.5 Per-repo agent access (read+propose / read only / hidden), Confidential repo flag, external-link and remote-image consent
- Spec: §12.2 last bullet; §4.5.21 Repositories and Agents panes; §11 Router "forced on for Confidential repos".
- Evidence: settings schema has no such keys (`internal/core/settings/schema.go:138-152`: only index.*, files.*, service.*,
  checks.off, ai.enabled, ai.repo_enabled). `IsConfidential` is stored (`internal/store/ledger.go:29`) but no op sets it
  (`repos.update` takes only `name`) and nothing reads it. MCP bridge exposes every tool to every registered repo.
- Size M. Impact MED (privacy knobs a cautious user would look for; AI is on-device only in v1, which limits the harm).

### 1.6 Daemon-side notification policy (`notifications` and `agents.activity` topics)
- Spec: §4.12; M7a row ("notifications never exceed caps in a 7-day simulated run"); catalogue topic `notifications`
  ("the daemon decided to post after applying the caps ... client only delivers", S49) and `agents.activity`.
- Evidence: `gen.TopicNotifications` and `gen.TopicAgentsActivity` are referenced only by the demo host
  (`internal/demo/shell/notify.go:150`, `internal/demo/shell/events.go:153`); the real daemon does not serve them (grep outside
  demo/gen = 0). The Swift side has a delivery sink, so caps/digest/quiet-start cannot be daemon-enforced today. Live agent
  sessions on the Agents page have no push topic.
- Size M-L. Impact MED-HIGH (Notifications are a Must row; the anti-noise caps are a trust promise).

### 1.7 Stale-read tracking and token-waste meter (§3.2 Should; §12.7 context ledger)
- Evidence: Read hook records path+blob oid (`internal/hook/events.go:82`), but nothing derives "stale read" or token waste
  (grep stale.?read / token.?waste = 0 in non-demo code). Size M. Impact LOW.

### 1.8 MCP: `roots/list` repo resolution and MCP resources
- Spec: §12.2 resolution order 1 `repo_path`, 2 `roots/list` (+`notifications/roots/list_changed`), 3 `--repo`, 4 cwd; resources
  `plumb://capsule/{subsystem}`, `plumb://doc/{doc_uid}`; M8 acceptance "MCP ... via roots/list returns worktree knowledge".
- Evidence: `internal/mcp/bridge.go:50-53` knows only `arg`, `cwd`, `repo_path`; `defaultRepo()` (bridge.go:209-226) is arg or cwd;
  no resources registered (`Server()` bridge.go:136-144 adds tools only). Verify items V35/V36 (roots support in clients) have no record.
- Size M. Impact MED (a user-scope MCP server run from the wrong cwd resolves the wrong repo; per-call `repo_path` is the
  working fallback).

### 1.9 Undo of Apply, 3-way merge, rejected proposals feeding `prior_matches`
- Spec: §12.6; V1-SCOPE-AUDIT M8 row "Apply ... refuses a changed base, has Undo"; §12.4 "Reject (reason -> future prior_matches)".
- Evidence: `proposals.apply` (`internal/service/proposals/review.go:375-420`) writes with `writeAtomic` and records `pre` hash, but
  there is no undo op in the catalogue (judgments.undo is for findings only). Base moved -> conflict only. Handover m89 §3 item 5 lists all three as not done (nd-04, nd-10).
- Size M each (Undo S-M: reverse patch when file sha still matches). Impact MED-HIGH (Undo is the safety net for the only user-approved repo write).

### 1.10 No `UserIntentToken` / write-gate enumeration test (never-break rule 3, invariant #4)
- Spec: §15.3 #4 ("every code path that writes inside a repo root requires a UserIntentToken; a test enumerates RepoWriteGate call sites");
  V1-SCOPE-AUDIT §2 M8 row.
- Evidence: grep UserIntent|RepoWriteGate = 0 outside the `repowrite` analyzer; `applyOp` relies on `HumanOnly` principal
  (`internal/protocol/dispatch/dispatch.go:158`) only. No `invariant4` test in `backend/tests/invariant/` (present: 1, 3, 7, 8, 11, 12, 15, 16, 17;
  no dedicated 2, 4, 5, 9, 10 tests found by name; 2 and 10 have partial coverage in store/ledger tests).
- Size S-M. Impact MED (design assurance rather than user-visible).

### 1.11 Heading-based decisions (`## Decision` + paragraph, inferred) have no producer
- Spec: §3.2 Decision Explorer "decision headings"; §10.10. Evidence: `tests/integration/m5_fixtures_test.go:188` skip ("adapter.DecisionFromDocSection has no producer").
- Size M. Impact MED (decisions found only in investigations/plain docs never appear; demo ADRs are fine).

### 1.12 Quality Report health metrics, Alignment, hybrid search/Ask, session review, `explain_constraint`, claim judgement
- Not built, but all scheduled after funding or v1.1 (V1-SCOPE-AUDIT B5): listed in section 5, not counted as gaps.

---

## 2. Stubbed / partial

| # | Item | Spec | Evidence | Size | Impact |
|---|---|---|---|---|---|
| 2.1 | `plumb impl-for <doc>` prints "not built yet: m89-05 adds it" (needs an op; `documents.implementation` exists in the catalogue and could back it) | §12.5 line 5444 | `internal/cli/app.go:79,85-89`; message names a task id, not user words | S | MED |
| 2.2 | `plumb check --base/--headless/--index-dir` refuse "not built yet" (PO deferred to v2, see section 5). Note the stale help text and that the shipped pre-push script cannot use `--base` | §12.5 | `internal/cli/check.go:65-77` | - | see 5 |
| 2.3 | `hooks install` writes the user-global `~/.claude/settings.json`, not per-repo `.claude/settings.local.json`; no per-hook toggles, no strict Stop mode, no Bash opt-in, matchers hard-coded not read from `AgentConventions.json` | §12.7 lines 5504, 5533; §4.5.21 Agents pane | `internal/cli/setup.go:24-29` (hookEvents), `setup.go:31` (settingsPath) | M | MED (global install changes every project's agent behaviour; contradicts "opt-in, per repo") |
| 2.4 | PreToolUse handler only pings the daemon and spools; does not deny a duplicate (PO deferred the guard to v1.1, but the code path half-exists) | §12.7 | `internal/hook/hook.go:76-85` | - | LOW |
| 2.5 | MCP `all` profile also lists `system_ping` and `account_get` as tools; core profile adds `list_decision_docs` (14 tools, spec says 13) | §12.1, §12.2.3 | `internal/mcp/bridge.go:35-41`; catalogue lists both | S | LOW |
| 2.6 | Local door authenticates by peer uid only; the macOS code-signature check through the audit token (cgo) is not built | AM1 §5.1 Local socket row | `internal/server/peer_darwin.go:7` (LOCAL_PEERCRED only) | M | LOW-MED (security hardening; any same-uid process can speak to plumbd) |
| 2.7 | AI: no pre-emption of a background job by an interactive one, no streaming, availability re-read on a 30 s tick not on wake, Today in All repositories has no narrative | §11.5, M9 row | handover m89 §3 item 7 (nd-06) | M | MED |
| 2.8 | Settings: per-task AI toggles, Router tiers, queue/skip choice and on-device-only switch are not settings keys (only `ai.enabled`, `ai.repo_enabled`) | §4.5.21 Intelligence | `internal/core/settings/schema.go:151-152` | S-M | LOW (all tiers map to one on-device model in v1) |
| 2.9 | Receipts on Today (no Today card kind for session receipts); proposals are one waiting row, not Today cards; no proposals live-update topic | §12.8, §4.5.20 | handover m89 §3 items 5, 6 (nd-04, nd-05) | M | MED |
| 2.10 | `get_agent_instructions` returns same-subject opposite-modality pairs, not the instrules conflict findings | §12.2.3 | handover m89 §3 item 8 (nd-08) | M | MED |
| 2.11 | Write path: no `register_idea` or `verify` tool (PO moved them to v1.1; the spec §12.6 diagram and §12.4 text still name them) | §12.2.3 | not in `mcp_tools.json` | - | see 5 |
| 2.12 | Eval rules that miss their planted findings on the `small` fixture: `provenance.refuted_restated@1`, `provenance.certainty_escalation@1`, `provenance.claim_lost_evidence@1` (claims such as "Our binnacle is S12X" have no checkable token; claim_key formula and pattern_key case disagree between generator and backend) | §10.9, §10.19, §15.3 #17 | `tests/eval/m5/m5_eval_test.go:150`, handoffs/m5-35.md "Not done"; `tests/integration/m5_fixtures_test.go:437` | M | HIGH (these are the "refutations stick" promise: an agent can re-derive a refuted fact) |
| 2.13 | `provenance.claim_contradicted_ai@1` and `alignment.surface@1` named in spec, absent in code (both v1.1 / M13) | §10.9, §10.20 | grep = 0 | - | see 5 |
| 2.14 | Linux/Windows watcher backends compile; core tests not run there (PO deferred) | AM1 §4.4 | `internal/watch/inotify_linux.go`, `rdcw_windows.go` | - | see 5 |

---

## 3. Known bugs (t.Skip and TODO/FIXME with substance)

Source-code TODO/FIXME: none in shipped Go code (`scripts/lint-stubs.sh` bans them; only the code-comments adapter's regex
mentions them). Every item below is a skipped test or an open handoff note.

| # | Skip / bug | Location | What is wrong | Size | Impact |
|---|---|---|---|---|---|
| 3.1 | **Incremental index != cold index** (invariant #7) | `tests/invariant/invariant7_test.go:51` | Incremental indexing leaves `imports@1` edges/evidence (Package.swift -> PackageDescription) and `claims.evidence@1` rows of deleted worktree and branch views behind. A hard v1 gate ("incremental equals cold"). 200-step run ~12 min. | M | HIGH (stale findings/evidence after branch or worktree deletion) |
| 3.2 | Refutation not recorded for code-span restatement | `tests/invariant/invariant17_refutations_test.go:120` | 0 `claim_refutations` rows for "Our binnacle is S12X" in `BINNACLE_MCU.md` (intent "other"), so `get_context` has no "Known non-facts" section there. Hard gate #17. | M | HIGH |
| 3.3 | `get_context` capsule differs from stored capsule | `tests/invariant/invariant16_sanitised_test.go:151` | get_context passes the ledger snapshot to the capsule builder, so it adds open findings ("Known issues", "1 open high finding"): 273 vs 231 tokens on Sources/EngineTrim. Decide which is right; also affects the sanitised-capsule invariant. | S-M | MED |
| 3.4 | `get_authoritative` has the worktree-snapshot subsystem lookup fault that `get_context` had | handover nd (nd-12); `internal/service/knowledge/authority.go:165` | Wrong or "subsystems not built" answer for agents in a worktree | S | MED |
| 3.5 | Heading decisions have no producer | `tests/integration/m5_fixtures_test.go:188` | see 1.11 | M | MED |
| 3.6 | Premise sentences are not claims | `tests/integration/m5_fixtures_test.go:437` | "Our binnacle is S12X" has no checkable token; fixture lower-cases the pattern_key | M | HIGH (same root as 2.12) |
| 3.7 | TRIM_CONTROL.md not classed as a gating doc | `tests/integration/m5_fixtures_test.go:556` | quality gate names README.md instead (intent "other") | S | MED |
| 3.8 | M5 eval: small profile skipped for the three provenance rules | `tests/eval/m5/m5_eval_test.go:150` | see 2.12 | M | HIGH |
| 3.9 | MCP golden tests stale | `tests/mcp/golden_test.go:85`, `:111` | Tool list and `knowledge.jsonl` golden predate propose_change/register_decision/report_session/supersede and the 13+3 list; the transcripts are the "golden MCP transcripts pass" acceptance for M8. Re-record and review. | S-M | MED |
| 3.10 | `TestAIFeedQueuesChangedDocs` fails ("queued jobs = 6, want 5") | handoffs/search-fix-2026-11-28.md "Not done" 3 | pre-existing since m89-01 | S | LOW-MED |
| 3.11 | `docs/index.md` marked superseded because one line beside a link says "superseded by ADR-0025" | search-fix handoff item 4 | wrong authority label from a nearby sentence; uninvestigated | S-M | MED (false "do not trust" on an index doc) |
| 3.12 | Progress bar barely moves during small runs; background derive refused on a full queue (retried later) | search-fix handoff items 2, 5 | daemon progress counts missing | S-M | LOW-MED |
| 3.13 | No tests for empty-blob symbols fix (bf4b4f27) or the settings re-index waiting (15576a8c) | search-fix handoff item 1 | untested regressions | S | LOW |
| 3.14 | MCP spec deltas: `get_context` has no `sections`; `get_history` has no per-commit sections/facts/headline; `impact_of_changes` has no `gate`; `docs_for_paths` no `line`; `before_create_doc` compares names/headings not body; `check_freshness` omits score 0 | handover m89 §3 item 8; decisions/m89-05-* | see section 4 | S-M each | MED |
| 3.15 | Skips that are environment-only (no action): `tests/invariant/mp_invariant_test.go:326,330` (lsof, git absent), `tests/integration/relocate_test.go:63` (no bookmark), `tests/mcp/live_test.go:47` (env var), `tests/conformance/real_harness_test.go:60`, `tests/conformance/demo_*_test.go` (record modes), `internal/testsupport/*` (sh/git absent) | - | - | - | - |
| 3.16 | Not yet run: a single clean full `go test ./...` after the last commits; 5 packages were red and fixed; `TestM89HeldByQuietStartAgrees` timeout under load; invariant 7 skipped | handover nd "Go gate" | - | S | MED |

Complete t.Skip list with a product reason (all others are environment guards): invariant16:151, invariant17:120 and :136,
invariant7:51, m5_fixtures:188, :437, :556, mcp/golden:85, :111, eval/m5:150. Total skip call sites in backend: 137 across 87 files; the
rest are "no git/sh/lsof/platform" guards.

---

## 4. Spec / code mismatches (MCP, CLI, protocol)

### MCP tools (catalogue: `backend/internal/protocol/gen/mcp_tools.json`; profile: `internal/mcp/bridge.go:35`)
| Tool | Spec (§12.2) | Code | Impact |
|---|---|---|---|
| `search` | inputs `intent[]`, `min_authority`, `kinds` incl. symbol/claim; results carry `known_non_facts`, `refuted` | params: query, kinds, path_prefix, mode, limit, repo_path (no `intent`, no `min_authority`) | MED (agents cannot filter by authority) |
| `get_document` | `include[]` (claims/findings/links/history/authority) | params: doc, path, part, section, max_tokens (no `include`) | MED |
| `get_context` | `sections[]` filter | no `sections` | LOW |
| `impact_of_changes` | `session_id`, result `gate:{status,message}` | no `session_id`, no `gate` | MED (the doc-debt gate is the Stop-nudge story) |
| `docs_for_paths` | `line` | no `line` | LOW |
| `find_decisions` | `include_options` (default true) | inverted: `omit_options` | LOW (rename for spec parity; "unit test asserts parity of names and input schemas" would fail) |
| `register_decision` | `evidence: EvidenceRef[]` | no `evidence` | LOW |
| `get_history` | commit, author/agent, sections, facts, cached headline | summary line only (no sections/facts/headline) | LOW |
| `list_decision_docs` | not in spec | extra core tool (the `list_decision_docs`/`get_document` id source) | LOW (document it in §12.2.1) |
| `system_ping`, `account_get` | not tools | exposed in the `all` profile | LOW |
| Resources `plumb://capsule/...`, `plumb://doc/...` | specified | not registered | LOW |
| Roots resolution | `roots/list` second | absent (see 1.8) | MED |
| Write-tool annotations | `idempotentHint: true, destructiveHint:false` | idempotentHint set; destructiveHint not set | LOW |
| `outputSchema` per tool | specified | generated from the catalogue (not re-checked) | - |

### CLI (spec §12.5 vs `internal/cli/*.go`, `cmd/plumb/main.go`)
- Present: status, add, search, doc, decisions, check (text/json/sarif/github, --fail-on, --rules), context, authoritative, docs-for, impact,
  history, freshness, instructions, hooks install|uninstall [--pre-push], doctor, integrations list|remove, install, mcp, version.
- Missing: `ledger export|import` (1.1), `index rebuild|stats|inspect` (1.4), `impl-for` (stub, 2.1), `annotations export|import` (M13 #12, v1.1),
  `review-session` (M13 #2), `what-if` (M13 #8, "v1.0 if green"; engine exists: `internal/engines/impact/simulate.go`, no op or command),
  `why-no` (M13 #1 was pulled into the demo; op `refusals.analyse` exists, no text CLI), `auth` (M14).
- Flag gaps: `plumb doc` has no `--freshness/--history` (separate commands instead); `plumb context --format md|json` only via global `--json`;
  `plumb impact` has `--range` but no `--staged/--working-tree/--paths` (positional paths); `plumb search --intent` absent.
- Exit codes match (0/1/2/3/4: `internal/cli/app.go:21-24`).

### Protocol (protocol/plumb.v1/openrpc.json, v1.6, 95 ops)
- Spec-named ops not in catalogue: `search.query`, `proposals.review` (AM1 5.4 examples; replaced by `knowledge.search`, `proposals.accept/reject/defer/apply`),
  `agents.sessionEvent`, `orgs.members.invite` (hosted, seam only). No ledger export/import op, no refusal-report persistence op beyond
  `refusals.analyse`/`refutations.record`, no activity delete op, no quality-report, annotations, or `ai` settings ops.
- Topics in catalogue but not served by the real daemon: `notifications`, `agents.activity` (1.6). `ai.jobs` is served.
- Ops served only in demo mode: `demo.changeFile`, `demo.reset` (intended).
- Session/handshake, close codes, back-pressure and cancel: implemented (`internal/protocol/session`, dispatch).

---

## 5. Deferred by the PO (do not build)

Source: V1-SCOPE-AUDIT PO block (2026-11-26), APP_DESIGN §3.3, handoffs/lead-handover-2026-11-28-nd.md, decisions/po-approvals-2026-11-26*.md.

- **`plumb check --base`, `--headless`, `--index-dir`**: v2 (PO 2026-11-28 10:40). Flags keep their plain "not built yet" refusal; pre-push hook runs without `--base`.
- Hosted service, accounts, orgs, payments: seams only (AM1 §1, §6); `Authenticator/Authorizer/Entitlements` hard-coded local owner.
- LAN companion, iPhone/iPad app, Away Access (M10, M11), App Review plan: after v1.0. LAN door and device pairing not built.
- Loopback HTTP Knowledge API (M14) and `plumb auth` tokens: v1.1.
- MCP extended tools `find_implementation`, `list_ideas`, `register_idea`, `knowledge_query`, `verify`: v1.1; `explain_constraint`: M13 #9 after funding.
- Hooks SubagentStart/SubagentStop and PreToolUse duplicate guard: v1.1 (`before_create_doc` stays).
- M13 after funding in order: #8 single-node impact simulation (v1.0 if green), #2 session review, #3 `plumb check` headless + CI tarball + formula,
  #4 hybrid search + Ask (embeddings), #6 Quality Report + health metrics, #9 `explain_constraint`. v1.1: Learn lens, claim judgement/contradiction sweep, widgets,
  Spotlight/App Intents, annotations export/import (`.plumb/annotations.json`), Alignment (`alignment.surface@1`), the rest.
- AI topic grouping and low-confidence AI intent classification; decay statistics (engine `internal/engines/decay` exists but is not surfaced); hosted AI provider.
- Time Machine whole-window mode; focused Map; in-app Index Inspector; Homebrew cask; activity-retention and entitlement settings panes; per-branch decision comparison (default branch plus badge).
- Linux/Windows `plumbd` installers and running core tests there (cross-compile gate stays); right-to-left test run; localisation beyond English.
- Scheduler budgets and thermal logic (v1: run on power and when idle only); on-device evals once per release by a human.
- Notarised DMG + Sparkle: thin version before early users, not for the demo; V58 (LaunchAgent survives Sparkle update) open, needs Developer ID.
- PO open question (not a build item): WP7 "open on the checked-out branch, not the default branch" awaits a PO yes (handoffs/lead-handover-2026-11-28-greenfield.md §4).
- Verify items with no record in decisions/verify/ that touch the backend: V18 (Claude Code hook stdin/`additionalContext`/deny contract), V35 and V36 (MCP roots, Cursor workspaceFolder),
  V37 (transcript JSONL). The other missing records (V2, V4, V9-V11, V15-V17, V20, V22-V30, V32, V41, V42, V45, V47, V50, V60) are Swift/CI/companion items.
