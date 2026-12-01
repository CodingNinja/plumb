# Finish plan: everything planned and not done, plus Plumb on our own workflow (2026-11-28)

Written from five read-only audits of master 4806c4ca. The evidence for every item is in
`design/plans/finish-audit-2026-11-28/`:

| File | What it checked |
|---|---|
| `audit-plans.md` | 321 tickets in 18 plan files against what landed on master |
| `audit-handoffs.md` | every Not done / Remaining list in 528 handoffs, deduplicated into items A1–F15 |
| `audit-backend.md` | the spec and AM1 against `backend/` and `protocol/` (sections 1–5) |
| `audit-apps.md` | the spec, StateMatrix, quality bar and site against the Mac app, iOS and `site/` |
| `audit-dogfood.md` | what it takes to use Plumb on this repository, plus a staged rollout |

Item references below (A3, B1, 1.2, M-2 …) point into those files.

## 1. Where we are, in one page

- **The planned tickets are done.** 311 of 321 tickets in the plan files landed. The ten that didn't are five Swift
  M2 tickets the Go core replaced on purpose, and five acceptance runs (m4-34, m5-37, m7a2-07, m7a2-08, mp-18). No
  feature ticket from any plan file is missing.
- **The open work sits outside the plan files.** It is in handoffs, the not-done queue (nd-02 to nd-12; only nd-01
  and part of nd-02 landed), the drill-in navigation tickets (nav-05/06/09/10/11/12), and two milestones built ad
  hoc with no plan file (M7b, M7c).
- **Nothing has been verified end to end on screen.** About 8 of 46 UI audit rows are green. The Swift test targets
  show roughly 350 PlumbKit and 313 PlumbShell failures, mostly snapshots nobody has reviewed. The Go suite hasn't had
  one clean full run since the last fixes.
- **v1 features still missing:**
  - Undo of Apply on proposals (a V1-SCOPE hard gate).
  - Ledger export and import (a "no data loss" hard gate).
  - The secret scanner.
  - Add Repository for several repositories at once, and the first-run "Understand this repository" briefing
    (demo beat 1).
  - The Repository page.
  - Four Settings panes that are still text only.
  - Session receipts on Today.
  - Several CLI and MCP gaps.
- **The release itself (M12) has no plan.** That covers the performance pass, the privacy pane and its record of
  what left the Mac, the diagnostic bundle, Sparkle updates and a notarised DMG, a real Help page and feedback
  address, and deploying the site.
- **Plumb can't yet be used safely on this repository.** Five things are wrong (`audit-dogfood.md` §1):
  - The user-wide hooks already send this repo's file paths to the installed daemon, which doesn't know the repo.
    They do the same for unrelated projects: a privacy bug.
  - Our 567 `decisions/*.md` files produce no decision records, so `find_decisions` would wrongly answer "none".
  - Commit messages produce junk "accepted" decisions.
  - Plumb treats its own test fixtures as project documents.
  - About 1,000 of 1,263 findings are noise about unlinked files.

  Each is small or medium to fix.
- **PROGRESS.md is stale.** It was last written 2026-11-26 and its header still says "M2 in progress".

## 2. How to run this

- **Tracks.** Each task carries one:

  | Track | Owns |
  |---|---|
  | GO | daemon, CLI, MCP |
  | MAC | the Swift app |
  | UIT | screen-driven UI tests (Opus); they take the PO's screen, so use holds |
  | DOG | dogfood setup, run by the lead |
  | REL | release |
  | OPS | the kit and repository hygiene |

- **Agents at once.** The last run allowed two at a time: one UIT and one other. With this plan we can usefully run
  three, one each of GO, MAC and UIT, if the PO allows. The landing rules stay as they are: squash-merge through the
  lock, and a gate on every ticket.
- **Models** (token-thrift rule): Sonnet by default. Opus for UIT, the ADR adapter, the incremental-index bug and the
  release signing work. Haiku for strings and chores.
- **Sizes:** S is under 2 hours of agent time, M is half a day, L is several days.
- **Order.** Phases run in order. Within a phase, tracks run in parallel. Dogfood (phase 1) runs beside everything:
  once stage 0 is live, every later ticket is built *with* Plumb.
- **Rules that still hold:**
  - Never quit, restart or reinstall `/Applications/Plumb.app` or its plumbd while fish-mfd uses it.
  - Timing checks only warn.
  - Don't hide unbuilt features.
  - Every ticket meets the "can a non-technical person say what this means" test from CLAUDE.md.
- **Owned elsewhere:** the Annotations and Notifications work is being built by session markdown-doc-app-66, starting
  2026-11-28. That covers the Notifications and Annotations Settings panes, `plumb ledger export|import`, and the
  daemon's `notifications` and `agents.activity` topics. Those items are marked **[-66]** below; don't schedule them
  twice. Their tickets are an-NN (annotations, incl. `.plumb/annotations.json` §9.5) and nt-NN (notifications), in
  `tickets/an-*.json` and `tickets/nt-*.json`.

## 3. Decisions

**Answered by the PO, 2026-11-28:** Q1 separate dogfood daemon; Q2 three agents at once (GO + MAC + UIT);
Q3 **full Timeline in v1** (Change Report, version compare, view at commit). Still open: Q4, Q5.

| # | Decision | Recommendation | Blocks |
|---|---|---|---|
| Q1 | How we dogfood: a separate dogfood daemon (installed app untouched, but this repo isn't visible in the app) or add this repo to the installed daemon once fish-mfd is quiet | Separate daemon now; move into the installed one at stage 2 | phase 1 |
| Q2 | How many agents at once | 3 (GO + MAC + UIT) | pace |
| Q3 | Timeline scope for v1: thin (as now) or Change Report + compare + view at commit (V1-SCOPE says keep; product-pages says don't invest) | Thin for v1, Change Report in v1.1 | fp-46 |
| Q4 | Developer ID and Apple team for notarising, the real feedback mailbox, the early-access endpoint and domain | Needed before phase 4 | phase 4 |
| Q5 | Leftovers: branch `site/preview-wip-2026-11-28` (38 changes), paused lead-84, stale worktrees | Review site-preview in fp-61; close lead-84 into ix-04 (fp-40); clean worktrees in fp-05 | none |

**Settled by convention (go ahead unless the PO objects).**
- **WP7, open on the checked-out branch:** do it. Xcode, GitHub Desktop and Tower all show the branch that's checked
  out (fp-29).
- **Undo of Apply:** build it. The HIG says every change a person makes can be undone, and V1-SCOPE makes it a gate.
- **Settings panes:** build them rather than hide them (rule: don't hide unbuilt features).
- **Help:** Help › Plumb Help opens a real page on the site (fp-63).
- **The pending spec deltas** (system accent, the 150 ms spinner, ⌥⌘C, "Judge" renamed "Finding"): keep the built
  behaviour, which follows the platform, and fold the deltas into APP_DESIGN in fp-04.

## 4. The task list

### Phase 0: make it safe and get a true baseline (about 2 days)

| ID | Track | Task | Why it matters to a user | Sources | Size |
|---|---|---|---|---|---|
| fp-01 | GO | **Hooks record only registered repositories.** `plumb-hook` drops events whose folder isn't under a repository the daemon knows (the daemon writes `run/repos.json`). | Today Plumb stores file paths from projects the person never added: a privacy bug | dogfood 1.1, task 12 | S |
| fp-02 | MAC | **Remove in Settings › AI assistants only removes what this copy installed.** Check the code path, and make Remove refuse with a plain sentence for any link it didn't write. | It could delete another install's `plumb` link | A13, E13 | S |
| fp-03 | REL | **Fix the first launch after an update (V58).** The old app unregisters its helper before the update, or the app runs plumbd itself for that one session, so an update never leaves Plumb dead until it's reopened. | Every update today can leave Plumb without its service | F2, V58 | M |
| fp-04 | OPS | **Rewrite PROGRESS.md from these audits.** Mark the DONE-unmarked items (C9, C11, C12, F12–F15), close F9 (old M2 tickets), and fold the approved spec deltas into APP_DESIGN. | The next lead reads the truth | audit-plans §PROGRESS, F9, F10, E6 | S |
| fp-05 | OPS | **Move landing scripts into git and clean worktrees.** Move `nd-merge.sh`, `ui-hold.sh`, `nd-common.md` and the reaper from `~/plumb-scratch` into `tools/agents/`. Remove the worktrees we don't need (keep ui-tests and swift-gate). Kill the stale test plumbd (pid 74052). Add `plumb mcp` bridges to the reaper. | The swarm survives a cleared scratch folder | F3, F4, F5, dogfood task 15 | S |
| fp-06 | MAC | **Swift gate (nd-02 rest).** Compile and land the two owed test files. Fix the three warnings. Get the PlumbClient, PlumbKit and PlumbShell test targets to compile and pass: look at every snapshot mismatch and re-record it or file it as a bug. | Without it no Swift change can be trusted | C1, C2, C4, C5, A45 | L |
| fp-07 | GO | **Go gate.** Refresh the stale MCP goldens and add the owed tests (empty-blob symbols, settings re-index wait, log rotation). Then one clean full `go test ./...` on master, recorded. | Same, for the daemon | C10, C13, B30 | M |
| fp-08 | UIT | **UI baseline run (uit-06).** One full rerun of every UI suite with the code as it is now. Remove the stale expected failure for the Sessions list. Record which audit rows are green. | We don't know what's broken on screen | A28, A43, ui-tests-audit | M |

### Phase 1: Plumb on our own workflow (starts beside phase 0; stages per `audit-dogfood.md` §5)

**Dropped by the PO on 2026-11-29: Plumb is no longer dogfooded on this repository; fp-12, fp-21 and fp-22 were cancelled.**

**Stage 0: the lead, read-only.**

| ID | Track | Task | Sources | Size |
|---|---|---|---|---|
| fp-10 | DOG | **Separate dogfood daemon** (per Q1). Use a fresh data folder, `~/.plumb-dogfood-2`, because the old one can't be upgraded by an agent. Extend `make dogfood-up` to pass `-setting` flags: `index.worktrees=recent`, `recent_max=16`, `recent_days=7`, start on `current`. Record first-index time and CPU (warn only). | dogfood §4, tasks 1, 3, 18 | S |
| fp-11 | DOG | **Repository setup.** Add a `.plumbignore` (`fixtures-demo/`, `Evals/`, `**/testdata/`, `backups/`). Restore `.mcp.json` pointing at the dogfood socket and check that the project server overrides the user-wide `plumb` server. In `.claude/settings.json`, allow the read tools and deny the four write tools. | dogfood 2.1, 2.4, 3.4, tasks 2, 4 | S |
| fp-12 | DOG | **Briefs and conventions.** Drop "dogfood stays OFF" from `nd-common.md` and every `*-briefs.md`. Add a short "Plumb: use it, don't obey it" section to CLAUDE.md and a `knowledge` line on ticket cards. Start `handoffs/plumb-dogfood-log.md` (wrong answers, five lines per round). | dogfood 3.3, 3.5, tasks 5, 9, 10 | S |
| fp-13 | DOG | **Decision and handoff noise.** `scripts/gen-decisions.py` writes links so DECISIONS.md and README reach `decisions/` and `handoffs/`; this removes about 900 orphan findings. Optionally add an index page for handoffs. | dogfood 1.5, task 8 | S |
| fp-14 | GO | **Hook matcher includes `mcp__plumb__.*`**, so session receipts show which Plumb tools an agent used. | dogfood 1.8, task 6 | S |
| fp-15 | GO | **Say which copy answered.** The bridge warns when the answer came from a different copy than the one the agent works in; today it falls back to the main checkout silently. | dogfood 1.6, task 7 | S |

Exit from stage 0: 10 real lead lookups with at least 9 right. No answer cites a fixture, a commit-sentence decision
or the wrong copy. The installed daemon and fish-mfd are unchanged.

**Stage 1: hooks for the lead plus builders.**

| ID | Track | Task | Sources | Size |
|---|---|---|---|---|
| fp-16 | GO | **Junk decisions from commit messages.** Read only a `Decision:` trailer or the subject, or keep commit-sentence decisions out of agent answers. | dogfood 1.3, task 11 | S–M |
| fp-17 | GO | **Read-only bridge profile `--tools read`.** | dogfood task 13 | S |
| fp-18 | GO | **`plumb hooks install` writes the project's `.claude/settings.local.json`**, not the user-wide file. Add per-hook switches and a strict Stop mode per spec. | backend 2.3 | M |
| fp-19 | DOG | **Turn on project hooks** (SessionStart briefing, PostToolUse, Stop, SessionEnd) for two builders per round. Check the briefing reads plainly and stays under about 400 tokens. | dogfood stage 1 | S |

Exit from stage 1: 2 rounds of at least 8 tickets. Receipts show tool use. At least 70% of builders call `get_context`
or `search` before their first edit. Bounces for "docs not updated" go down. Load stays within stage-0 figures plus
50%.

**Stage 2: every agent, write tools.**

| ID | Track | Task | Sources | Size |
|---|---|---|---|---|
| fp-20 | GO (Opus) | **The ADR adapter reads decisions in a root `decisions/` folder, including files without numbers,** with stable keys and the date-prefix collision fixed. This helps every customer repository built the same way, not only ours. | dogfood 1.2, task 14; readiness T1 | M–L |
| fp-21 | MAC | **A place to review proposals for this repository.** Spike an app instance on the dogfood socket (never the installed copy), or move the repo into the installed daemon when fish-mfd is quiet. | dogfood 1.7, tasks 16, 17 | S + PO |
| fp-22 | OPS | **Route the write tools through the kit.** `report_session` once per ticket from the senior reviewer; `register_decision` only through `swairm decide`. | dogfood stage 2 | S |

Exit from stage 2: 3 rounds of at least 10 tickets. PO review takes under 10 minutes per round, more than half the
proposals are accepted, and `find_decisions` returns our `decisions/*.md` on 5 spot checks.

### Phase 2: what users see first is right (the bug sweep: nd-03 and nd-12)

| ID | Track | Task | Sources | Size |
|---|---|---|---|---|
| fp-23 | MAC (Haiku/Sonnet) | **Plain words everywhere.** Fix:<br>• raw codes "(missing_file)" and "(other)";<br>• "Refutation re-derived";<br>• "worktree" in 9 catalog values and the sidebar footer;<br>• "index / cache / judgments" in the Remove alert;<br>• "Subsystem topic around X";<br>• "Checking main 849h 21m";<br>• task ids in tooltips;<br>• the "Not shown yet" and "does not watch yet" footers. | A1, A3, A4, A7, A12, B12, apps Q-items 15 | M |
| fp-24 | MAC | **Numbers agree or explain themselves.** "Today 12" against "Seven things"; Project areas 5 against 6; the sidebar Findings total against the window count; the briefing's "Not built yet" list cut at 8 without saying so. | A2, A10, A29, B11 | S |
| fp-25 | MAC | **Every mark explains itself.** Add text, tooltip and VoiceOver words to Briefing card marks; make the mark key show only the marks on that page; fix "No model is connected" sitting above "On-device AI is ready"; Verify says why it can't open. | A8, A11, A14, A15, A23 | S |
| fp-26 | MAC | **Shortcuts and menus.** Fix the ⇧⌘L and ⌘1–3 clashes. Add a registry test that no two active commands share a key. Put every menu item in the registry. Add the missing menus from §4.8 (Document, Repository, Help, Open Quickly, Install Command Line Tool). | A5, A6, A9, C3, apps 13 | M |
| fp-27 | GO (Opus) | **Index correctness.** An incremental index equals a cold index (invariant 7). Refutations stick for restated claims (invariant 17, and the three provenance rules that miss their planted findings). `get_authoritative` falls back to the default copy. Settle the capsule's token difference. | B1, B2, B3, B4, backend 3.1–3.8 | L |
| fp-28 | GO | **Wrong labels.** A nearby "superseded by" line marks the wrong document superseded; heading decisions (`## Decision`) have no producer; TRIM_CONTROL is classed "other"; claim and pattern keys disagree with the fixture generator. | B5, B6, B7, B9 | M |
| fp-29 | GO+MAC | **WP7: open on the checked-out branch.** | D1, E1 | M |
| fp-30 | GO+MAC | **Progress that moves.** Small runs report done/total; the footer stops flashing "Indexing…"; background derive isn't refused on a full queue; the offline window keeps answering VoiceOver (no once-a-second redraw); "Show Log" in the offline state opens `plumbd.log`. | A40, A41, A44, B10 | M |
| fp-31 | GO | **Housekeeping the user never sees, until it bites.** Prune activity past 90 days. Keep the previous L2 rows when an engine fails. Make the migration backup safe (write a .partial file, then rename). Count open findings in SQL past 5000 rows. Record a document as read so it stops saying "new" (`inbox_marks`). | backend 1.3, B13, B17, B18, B34 | M |

### Phase 3: finish the v1 features

| ID | Track | Task | Sources | Size |
|---|---|---|---|---|
| fp-40 | GO | **Indexing scale.** ix-04: documents from the tip tree, history as backfill. Close lead-84 into it. Answer the five open indexing-limits questions with defaults: history depth, an "Index earlier history" button, and the worktree cap. | audit-plans, D3, B20, E4 | L |
| fp-41 | MAC | **Add Repository for real.** Choose a folder of folders and get a "Found 6 repositories" sheet; a Confidential switch; plain help when git is missing; a folder that isn't a repository explained, not shown as an error. | apps M-1 | M |
| fp-42 | MAC+GO | **First run: "Understand this repository".** A briefing plus the first-scan aha card (demo beat 1). | apps M-2 | M–L |
| fp-43 | GO+MAC | **Proposals, part 1 (nd-04).** Undo of Apply (gate), a live proposals topic, proposals as Today cards including All repositories. | B23, backend 1.9 | L |
| fp-44 | GO+MAC | **Proposals, part 2 (nd-10).** 3-way merge; rejected proposals feed `prior_matches`. | B23 | M |
| fp-45 | GO+MAC | **Session receipts on Today (nd-05).** A new card kind. | B24, E9 | M |
| fp-46 | MAC | **Repository page** (Briefing, Quality, Integrations; Go › Repository ⇧⌘U). | apps M-3 | L |
| fp-46b | GO+MAC | **Full Timeline (PO, Q3):** Change Report, version compare, view at commit, shallow-clone and git-error states (StateMatrix S-6). | apps P-13, S-6; V1-SCOPE M7c | L |
| fp-47 | GO | **Secret scanner and `safety.secret_in_doc@1`.** Mask keys in capsules and MCP snippets. | backend 1.2 | M |
| fp-48 | GO+MAC | **[-66, an-00..an-08] Annotations: ledger export and import,** `plumb ledger export\|import`, and the Annotations pane. | backend 1.1 | L |
| fp-49 | GO+MAC | **[-66, nt-01..nt-06] Notifications: daemon topics** `notifications` and `agents.activity` with the §4.12 caps, and the Notifications pane. | backend 1.6, apps 3 | M–L |
| fp-50 | GO+MAC | **Privacy and Advanced panes.** Per-repo agent access (read and propose / read only / hidden), the Confidential flag, consent for links and remote images, private mode; Advanced (index location, check interval, log level, Reset Plumb…). | backend 1.5, A30, A32 | M–L |
| fp-51 | MAC | **Repositories follow-ups (nd-09).** "Not indexed / Index now" in the Scope menu, and Prioritise on an indexing error. | A31, A50 | M |
| fp-52 | GO | **CLI (nd-07).** `plumb impl-for`; `~/.local/bin` links on first launch; the Connect pane writes config after confirmation; `plumb index rebuild\|stats\|inspect --dump-derived` (replaces the in-app Index Inspector); `why-no` and `what-if`. | B25, backend 1.4, 2.1 | M |
| fp-53 | GO | **MCP spec deltas (nd-08).** Parameter gaps (search `intent`/`min_authority`, get_document `include`, impact `session_id`/`gate`, find_decisions `include_options`, register_decision `evidence`); profile tool counts; `roots/list` resolution and `plumb://` resources; `get_agent_instructions` conflicts; get_context `sections`; get_history per commit. | B22, backend 1.8, 2.5, 2.10, 3.14 | M |
| fp-54 | GO+MAC | **On-device AI (nd-06).** Re-read availability on wake; a narrative in All repositories; one-liners inside the card; count and throttle jobs per screen; pre-emption and streaming in the router; AI settings keys. | A24, A25, B21, B28, backend 2.7, 2.8 | L |
| fp-55 | MAC | **Drill-in navigation.** nav-05 (deeper drill), nav-06 (map node to page), nav-09/10/11/12, offline state in the narrow column, relaunch into a drill, resize mid-flight, one Reduce Motion policy for about 22 places, and nav-ai-icon. | A19–A22, B27 | L |
| fp-56 | MAC | **Lists behave like Finder.** Space opens Quick Look on every list; Sessions gets a search field; the "Probably <path>" banner; `missing_anchor` navigates; the file page gets last changed, impact and syntax colour. | apps P-15, A27, A39, A52 | M |
| fp-57 | GO | **Local socket checks the code signature**, not just the user id (AM1 §5.1). | backend 2.6 | M |

### Phase 4: verify, then release (M12)

| ID | Track | Task | Sources | Size |
|---|---|---|---|---|
| fp-60 | UIT | **Every UI audit row green.** All 46 rows; every M89 screen in light and dark with an accessibility check; the Repositories flow including the real Remove alert; proposal review shortcuts; Reduce Motion; fill the 28 empty StateMatrix snapshot cells. | A16–A18, A42, A43, C21, apps StateMatrix | L |
| fp-61 | REL | **Website.** Review the site-preview branch (Q5); add `/help`, download and appcast pages; the early-access endpoint; deploy config. | D10, E3, apps 11 | M |
| fp-62 | REL (Opus) | **Updates and distribution.** Sparkle with Check for Updates…, a notarised DMG pipeline under the Developer ID (Q4), and the diagnostic bundle. | apps 10, M12 | M–L |
| fp-63 | REL | **Help and feedback for real.** `HelpLinks.help` goes to the site's /help; a real feedback mailbox (Q4); a chord for Use Selection for Find. | E7, A51 | S |
| fp-64 | REL | **Performance pass on a quiet machine,** once. Cold index (190 s wall for 27 s CPU, idle in `Lane.collect`); 120 Hz lists; no beachballs; the logged PERF-WARNs. | C17, B20 | M |
| fp-65 | REL | **Acceptance runs.** m4-34, m5-37 with `make perf-m5`, m7a2-07 (Today goldens, now the Briefing), m7a2-08, mp-18, an M9 acceptance, and new M7b and M7c acceptance lists (they have no plan file). | C22, audit-plans | M |
| fp-66 | REL | **Final full gate** (Go, Swift, UI) on master, then the PO reinstalls, quitting and reopening Plumb by hand once. | nd-13 | M |

### Later (v1.0 if green, otherwise v1.1; not scheduled)

- **Bigger extras:** the risk register (A54), directory links and generated folder index pages (D4), Verify mode
  VM-1..4 (A53), extras for the Systems page, Findings and the Refusal report (D5–D7), and cheap symbol history extras
  (D2).
- **M13 #8:** the impact simulation UI.
- **Small polish:** print with tables and diagrams (A36), and the rest of the small items in `audit-handoffs.md` A
  and B that are not listed above.

### Not to build (deferred by the PO)

- **v2:** `plumb check --base/--headless/--index-dir`.
- **Long-term, seams only:** the hosted service, accounts and payments.
- **After v1.0:** the iPhone/iPad companion and Away Access (M10, M11).
- **v1.1:**
  - the HTTP Knowledge API and `plumb auth` (M14);
  - the MCP tools `find_implementation`, `list_ideas`, `register_idea`, `knowledge_query` and `verify`;
  - the SubagentStart and SubagentStop hooks and the PreToolUse guard;
  - `claim_contradicted_ai` and `alignment.surface`.
- **Other:** Linux and Windows installers.

## 5. Size of the whole thing

| Phase | What | Rough agent time |
|---|---|---|
| 0 | Safety and baseline | about 3–4 agent-days (fp-06 is most of it) |
| 1 | Dogfood stages 0–2 | about 1 day of setup, then it runs beside the rest; fp-20 is the big one |
| 2 | Bug sweep | about 5–6 agent-days |
| 3 | v1 features | about 23–29 agent-days including the full Timeline, excluding fp-48/49 (owned by -66) |
| 4 | Verify and release | about 8–10 agent-days, plus PO steps (Developer ID, mailbox, endpoint) |

With three tracks running in parallel, that is roughly three weeks of wall time, if the machine isn't shared
with heavy builds from other sessions.
