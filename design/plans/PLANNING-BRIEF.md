# Planning brief for the parallel tracks (2026-11-25)

> **Superseded 2026-11-29.** Plans are no longer JSON files in this folder: tickets live in swairm (`swairm role planner` says how to write and import them). This brief is kept for its project rules; the plan-file format and the `tools/agents` commands it names are gone. Each old plan's notes and acceptance list are in `design/plans/<milestone>-plan.md`.

You are a **planner**. You write ONE plan file, `design/plans/<milestone>.json`, and nothing else (no code, no spec
edits, no commits). The lead reviews and commits it. Read only what this brief points to, using grep -n and Read
with offset/limit (never whole large files).

## Context in five lines
- AM1 (`design/amendments/AM1-go-core.md`, approved) moved the core to Go (`plumbd`), every client talks `plumb.v1`
  (JSON-RPC over WebSocket), Swift apps are clients. Read AM1 §3, §4 (all), §5 (skim), §7, §12 (all).
- The repo is being restructured by M0c right before your plan runs. **Write every path in the NEW layout**:
  `design/repo-layout.md` (read all). Go module is `plumb.app/backend` in `backend/`; Apple code in `clients/apple/`;
  the contract in `protocol/plumb.v1/`; Make targets `test-backend`, `lint-backend`, `cross-backend`,
  `test-apple-pkg`, `test-mac`, `test-ios`, `lint`, `test`.
- M0b (Go bootstrap + spikes) is landing now: read `handoffs/m0b-*.md` for what exists (packages, chosen SQLite
  driver, watch backend, protocol generator, plumbd session layer, Clock in `internal/core/clock`).
- Frontend and backend now run as **parallel tracks**: A = M2 (git, watch, store), B = M3a (pure content: markdown,
  adapters, source), C = M6a (contract + demo data), D = M6b (Mac design system + reader). Phase 1 runs A and C;
  phase 2 starts B and D when C has landed, while A continues.
- Product spec: `design/APP_DESIGN.md` (about 6,000 lines; behaviour, SQL and engine rules still hold), and
  `design/BUILD_PROMPT.md` §6 for the milestone's original deliverables and acceptance. AM1 wins where they differ.

## Plan file format (copy the shape of `design/plans/M0b.json`)
`{milestone, title, notes[], acceptance[], tasks[]}`; each task:
`{id, slug, title, spec[], scope[], deps[], review, hard, size, model?, landGate, notes}`.
- `id`: `<milestone lower-case>-NN` (e.g. `m3a-04`). `slug`: short kebab.
- `spec[]`: exact citations an agent reads, with APP_DESIGN line ranges (`§10.3 lines 4321-4360 (what)`) and AM1
  sections (`AM1 §12 S9`). Agents read ONLY these, so make them complete and tight.
- `scope[]`: bash `case` globs (`backend/internal/markdown/*` covers subfolders); the commit hook rejects files
  outside them. Tasks that can run at the same time must have **disjoint** scopes. Decision files:
  `decisions/<id>-*`; verify files by name (`decisions/verify/V9.md`).
- `deps[]`: ids in the SAME plan only (the runner cannot see other plans).
- `review`: true only for hard tasks, shared contracts (schemas, interfaces other tasks consume), storage and
  never-break-rule code. Small or mechanical tasks: false (a reviewer + finisher costs two extra agent runs).
- `hard`: true runs Opus. `model`: omit for Sonnet (default); `"haiku"` for mechanical chores (moves, renames,
  copying SQL, generated boilerplate); the runner escalates a blocked Haiku to Sonnet, Sonnet to Opus.
  The FIRST task of a plan always runs on Opus (wiring); keep it thin (contracts, types, wiring only).
- `size`: S (≤ 30 min), M (≤ 1 h), L (≤ 2 h). Split anything bigger.
- `landGate`: the narrowest command that proves the task (`make test-backend && make lint-backend` for Go;
  add `make cross-backend` when platform files change; `make test-apple-pkg` for Swift packages; `make test-mac`
  ONLY if the Mac app target changes: it builds the whole app, ~4 GB and heavy CPU).
- `acceptance[]`: the milestone's checks (from BUILD_PROMPT §6 / APP_DESIGN §16, adapted to Go by AM1). The
  verifier runs exactly these in a fresh clone; each must be a command plus the expected result.
- Last task: `<id>-NN acceptance` (review false), deps on every leaf, gate `make test && make lint && make cross-backend`.
- Critical path first: order tasks so the longest dependency chain starts earliest (the runner also sorts by it).
  Aim for 2-3 tasks ready at once most of the time.

## Rules every plan must encode (put them in plan `notes` or task `notes`)
- Never-break rules (BUILD_PROMPT §3) and AM1 §4.4 lint rules. Cite the AM1 §12 seams that shape each task by id.
- Modern Go (AM1 §4.1): json/v2, slog, iterators, os.Root, testing/synctest, injected `clock.Clock`.
- Token thrift for agents: read only cited ranges; filter build output; never `cat` a log; checkpoint often.
- Shared files across concurrent plans (one owner each; others never edit, they `tools/agents/ask`):

| Path | Owner while phases 1-2 run |
|---|---|
| `backend/internal/core/*` (shared id and value types) | M2's first task only; additions by others go through `ask` |
| `backend/internal/{git,watch,store,indexer,testsupport}/*`, `backend/tests/{invariant,integration}/*` | M2 |
| `backend/internal/{markdown,adapters,source}/*`, `backend/tests/content/*` | M3a |
| `protocol/plumb.v1/*`, `backend/cmd/plumb-protogen/*`, `backend/internal/protocol/gen/*`, `backend/internal/demo/*`, `backend/cmd/plumbd/*`, `clients/apple/packages/PlumbClient/Sources/PlumbClient/Generated/*`, `clients/web/generated/*`, `fixtures-demo/*` (committed demo data) | M6a |
| `clients/apple/**` except PlumbClient/Generated | M6b |
| `Makefile` | the first task of each plan only, and only to add that plan's own targets |
| `backend/go.mod`, `backend/go.sum` | shared: on conflict take master's, re-run `go get` + `go mod tidy` |

- Reference code: the Swift M2 implementation and its tests are on branch `swift-core-m2`
  (`git show swift-core-m2:Packages/PlumbKit/Sources/PlumbGit/...`), with handoffs `handoffs/m2-*.md` and decisions
  `decisions/m2-*.md`. Go tasks port behaviour and tests from there; they do not port Swift idioms.
- Fixtures: `make fixtures` writes `fixtures/entropy-<profile>/` (gitignored); tests skip with a reason when missing,
  and fail when `PLUMB_REQUIRE_FIXTURES=1` (set by acceptance and the verifier).

## When you finish
Write the JSON (valid: `python3 -m json.tool` it), then answer with: the file path, task count, the critical path
(ids), the peak number of tasks ready at once, a one-line risk list, and anything you had to assume.

## Phase 3 addendum (2026-11-25): M3b and M7a run alongside M3a and M6b

The PO asked for more parallel work. State on master: M0b, M0c, **M2-go (done)**, **M6a (contract + demo backend,
done or landing)**; running: **M3a** (`design/plans/M3a.json`) and **M6b** (`design/plans/M6b.json`, starting now).
Read the plans of the tracks that run next to yours (their `notes` and task `scope`s) so your scopes stay disjoint.

Ownership while phase 3 runs (replaces the phase 1-2 table where they differ):

| Path | Owner |
|---|---|
| `backend/internal/{markdown,adapters,source}/*`, `backend/tests/content/*` | M3a (still running) |
| `backend/internal/{snapshot,identity,lineage,attribution}/*` (or the package names M3b picks; list them in plan notes), `backend/internal/store/*` and `backend/internal/indexer/*` for M3b's new tables and passes, `backend/tests/{invariant,integration}/*` | M3b |
| `backend/internal/core/*` | M3b's first task only; others `ask` |
| `protocol/plumb.v1/*`, `backend/internal/demo/*`, `fixtures-demo/*`, generated code | M6a's owners are finished: a track that needs a new op or demo data adds ONE small task for it at the start of its plan (protocol + demo + regenerate), scoped to exactly those files |
| `clients/apple/packages/PlumbKit/*` (PlumbDesign, PlumbRender) | M6b |
| `clients/apple/mac/Sources/{DevReader,Features/Reader,Scenes/DocumentWindow*}`, `clients/apple/mac/Resources/Reader.xcstrings` | M6b |
| a NEW Swift package `clients/apple/packages/PlumbShell/*` (shell, Today, triage view models and views; depends on PlumbKit's PlumbDesign and on PlumbClient), `clients/apple/mac/Sources/{Features/Shell,Features/Today,Scenes/MainWindow*,MenuBar}*`, `clients/apple/mac/Resources/Shell.xcstrings`, `clients/apple/mac/Tests/Shell/*`, `clients/apple/uitests/MacUITests/Today*` | M7a |
| `clients/apple/mac/Sources/PlumbApp.swift`, `clients/apple/project.yml` | shared hot files: M7a's first task and M6b's m6b-27/m6b-30 only; small edits (scene registration, target links); expect a rebase |
| `Makefile` | the first task of each plan only, its own targets only |

M7a specifics:
- Build against `plumbd -mode demo` (M6a's shell-area ops: read `handoffs/m6a-05.md` and the shell ops in
  `protocol/plumb.v1/openrpc.json`). Swift never reads repo files or SQLite; every fact comes through PlumbClient.
- **Design components come from M6b** (`m6b-08` basis atoms, `m6b-09` signal atoms, `m6b-17` rows/cards, `m6b-18`
  panels). The runner cannot wait on another plan, so write **two plan files**: `design/plans/M7a.json` (tasks that need
  only what is on master now: PlumbShell package wiring, window model, 9-row sidebar and shortcuts, Scope pill, lens data
  model, Today/triage view models and keyboard logic with unit tests, undo, attention budget and notification policy
  with the 7-day simulation, menus and commands, menu bar extra) and `design/plans/M7a2.json` (views that compose M6b
  components: Today cards and screen, Morning Review, quiet-start banner, UI tests, screenshots QA, acceptance). The
  lead launches M7a2 when m6b-17 and m6b-18 have landed. Ids: `m7a-NN` and `m7a2-NN`.
- Xcode load: only one Xcode build (`make test-mac`, `make ui*`) at a time across ALL running plans. Put Mac-app tasks
  late and few; most work gates on `swift test --package-path clients/apple/packages/PlumbShell` (add a `test-shell`
  target in the first task and include it in `test-apple-pkg`).

M3b specifics: BUILD_PROMPT §6 M3 (the snapshot/identity half; M3a's plan note lists what was deferred) plus the
follow-ups under PROGRESS "Known issues" that name M3b (replace M6a's demo render converter with m3a-23's builder only if
m3a-23 has landed when that task runs: otherwise leave it out and say so; merge contentfix into testsupport).
Cite AM1 §12 seams (S4, S8, S9, S27, S28, S31 at least). M3b tasks that need an M3a package not yet landed must say so
in `notes`; order the plan so they come last, and list them in your answer so the lead can delay the launch if needed.

## Phase 4 addendum (2026-11-25): M4 and M5, the deterministic engines

State: M2-go, M6a done; M3a nearly done; M3b (snapshots + identity) running, its part 2 (m3b-24..29) not yet
started; M6b, M7a running. **M4 and M5 launch only after M3b lands**, so plan against M3's interfaces: read
`design/plans/M3a.json` and `design/plans/M3b.json` (notes + task titles) and the landed handoffs
`handoffs/m3a-*.md`, `handoffs/m3b-*.md` (Done/Needs sections only). Where an interface you need is planned but not yet
landed (m3b-16..29), cite the planned task id and say so in the task notes.

Sources: BUILD_PROMPT §6 M4 (lines 225-236) / M5 (lines 237-250), APP_DESIGN §8.6, §10.0-§10.19 and §16 (line 5776),
AM1 §12 seams. P1 (L1/L2 purity, injected `as_of` and `ledger_hash`) is the first never-break rule: engines are pure
functions; no wall clock, no ledger reads inside an engine.

Ownership while phase 4 runs:

| Path | Owner |
|---|---|
| `backend/internal/engines/{attribution,docid,lineage,linkres,reattach,snapshots}/*` | M3b (landed or landing; others `ask`) |
| the engine framework M4 introduces (L1/L2 runner, `Basis`/provenance/evidence types, findings and finding states, rule registry, suppression, attention items), as new packages under `backend/internal/engines/` named in M4's notes, plus M4's own engines (§10.5-§10.7, §10.12) | M4 |
| M5's engines (§10.8-§10.19) as new packages under `backend/internal/engines/` named in M5's notes | M5 |
| `backend/internal/store/*` new tables/queries for findings and engine output | the plan that introduces each table; name the files exactly |
| `backend/internal/core/*` | M4's first task only; others `ask` |
| `backend/tests/{invariant,eval}/*` | M4 creates the eval harness for engines (precision/recall against `expectations.json`); M5 adds files under its own subfolder |
| `protocol/plumb.v1/*`, generated code, demo | one small task at the start of a plan, only if an op is truly needed now (most engine output reaches clients in M7b/M8) |

M5 depends on M4's framework, and the runner cannot wait on another plan. So M5's plan assumes M4 has landed, and its
first task verifies that (fails fast with a clear message if not). The lead launches M5 when M4's framework tasks have
landed; M5's notes must name those M4 task ids.

Speed rules learned in phases 1-3 (put them in plan notes):
- **landGate scoped to the package**: `cd backend && go test -race ./internal/engines/<pkg>/... && make lint-backend`.
  Use `make test-backend` (whole module, -race) only for tasks that change shared packages (`core`, `store`,
  `indexer`, the engine framework itself) and for the acceptance task. Today the whole-module run was the largest
  single cost: about 40 runs of 1-2 min each under load.
- Builders iterate with package-scoped `go test` and run the full gate once, at the end.
- Long commands follow README rule 13 (`tools/agents/job`, never wait in a loop).
- `review: true` only for the framework, the purity/evidence enforcement and the eval harness; per-rule engines with
  golden tests are `review: false`.
- Prefer many S/M tasks with disjoint packages: aim for 3 ready at once.
- **Timing checks only warn, everywhere** (PO rule 2026-11-25, replaces the earlier "WARN in gates, quiet run + hard
  in acceptance" rule). Any assertion about how long something takes (perf budgets, p95s, "< 300 ms", "within 1 min",
  storm-collapse timing, first-paint budgets, triage-time limits) goes through `testsupport/perfwarn.Check` (Go) or
  `PerfWarn.check` (Swift, PlumbSnapshotSupport). Over budget it prints
  `PERF-WARN <metric>: <measured> (budget <n>, load <avg>)`, appends one JSON line to `.build/perf-warnings.jsonl`
  (the ledger) and passes, in land gates and in milestone acceptance alike. There is no strict mode and no
  quiet-machine run in acceptance. Keep every budget number in the plan, worded as "time recorded as PERF-WARN against
  the <n> budget". Do not chase slowness now: one perf pass runs in M12, on a quiet machine, over the ledger.
  Correctness deadlines stay hard (a wait for something that must happen, a hang guard, a time limit): only "it
  finished, but too slowly" becomes a warning.

## v1 lean rules (PO 2026-11-26)

**Principle (PO):** v1 is the funding-round app, so it must be shippable, trustworthy and impressive in a demo; "we can
over-engineer in v2". Cheap seams stay (`design/architecture-seams.md`). These rules come from
`design/plans/V1-SCOPE-AUDIT.md` list A and **bind every plan written from now on** (M7b and later, MP, and any
re-plan). M4 and M5 already carry them. The spec wording was edited on 2026-11-26 (lead-44, `decisions/po-approvals-2026-11-26b.md`);
where a plan and an older spec line disagree, these rules win for plans.

1. **Reviews (A1):** `review: true` only on shared contracts and the code that enforces a never-break rule (for example
   the store that enforces "no finding without evidence", the first store of a family, the wiring task, the eval
   harness). A later store of the same family, a lint rule, or a dumper is `review: false`.
2. **Determinism (A2):** L1 is compared byte for byte. L2 (the findings layer) is compared as the same findings (ids,
   states, severities, evidence), through a findings summary, never a row-by-row byte dump. Do not plan canonical
   encodings only to make L2 bytes equal.
3. **No "as of a date" work (A5):** no new callers of `ledgerview.AsOf`, no Time Machine or historical-`as_of` hooks
   before v1.1. The day-boundary `as_of` for today's L2 stays.
4. **`plumb auth` tokens (A4):** not in M8. They move to M14 (the HTTP Knowledge API). Keep invariant #10 for MCP: no
   agent path can create a human judgment.
5. **M9 scheduler and evals (A7):** run AI only on power and when idle, with no budgets (thermal, power-tier and budget
   logic out). On-device evals run once before each release, by a human, not nightly.
6. **Snapshot matrix (A8):** every state is snapshotted in light and dark. All four appearances (adds Increase
   Contrast and Reduce Transparency) only on the six golden screens.
7. **Right-to-left test run (A9):** deferred, since v1 ships English only. The pseudo-localisation run stays.
8. **AM1 M12 row (A10):** keep the cross-compile gate (Linux and Windows build); defer running the core tests on Linux
   and Windows.
9. **Health metrics (A6):** are not an M5 engine. They are part of M13 #6 (Quality Report).
10. **New-plan ratio (A12):** from M7b on, keep the framework-to-feature task ratio at or below 0.5, and list the
    framework tasks in the plan's notes (one note naming them by id).
11. **Smallest correct design:** prefer it, and have builders flag framework-heavy work in their handoff.
12. **Merge tiny tasks:** an eval-suite task and the fixture-check task that fixes what it finds are one task.
13. **No new iOS work, and iOS is out of per-task gates (PO 2026-11-26).** The companion (M10), Away Access (M11) and any iPhone preview are deferred to after v1.0. Plans carry no iOS tasks and no `make test-ios`/`make ui-ios` in `landGate`. The existing iOS code keeps one cheap compile check in milestone acceptance only.
14. **v1 scope decisions (PO 2026-11-26, `decisions/po-approvals-2026-11-26b.md`):** M9 is rich on-device AI (six tasks, design §11.4); MCP is the 13 core tools plus `get_agent_instructions`, `check_freshness`, `get_history`; SubagentStart/Stop hooks and the PreToolUse guard are v1.1; decay statistics (m5-24) are v1.1; precision ≥ 0.95 is a hard gate and recall 0.80–0.90 only warns. Build order: M4 → M5 (+MP) → M7b → M7c → M8 core → M9 → M13 #1 → demo hardening.
