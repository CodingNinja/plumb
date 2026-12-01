# Plumb plan audit: planned tickets that never landed (master 4806c4ca, 2026-11-28)

Method: 321 tickets read from design/plans/*.json (18 plans) plus tickets/*.json (12 gf-* and t-01). A ticket counts as
LANDED when a commit on master has a subject starting `<id>:` (or an `Agent-Task:` trailer naming it). Non-landed ones were
then checked against handoffs/, PROGRESS.md, lead handovers and the code. Read-only; nothing in the repo was changed.

## 1. Counts per plan

| Plan | Tickets | Landed | Not landed |
|---|---|---|---|
| M0b | 10 | 10 | 0 |
| M0c | 2 | 2 | 0 |
| M1 | 10 | 10 | 0 |
| M2-go | 20 | 20 | 0 |
| M2 | 15 | 10 | 5 |
| M3a | 25 | 25 | 0 |
| M3b | 29 | 29 | 0 |
| M4 | 34 | 33 | 1 |
| M5 | 35 | 34 | 1 |
| M6a | 6 | 6 | 0 |
| M6b | 30 | 30 | 0 |
| M7a | 16 | 16 | 0 |
| M7a2 | 8 | 6 | 2 |
| M89 | 15 | 15 | 0 |
| M8a | 6 | 6 | 0 |
| MP | 23 | 22 | 1 |
| SITE | 6 | 6 | 0 |
| TQ | 19 | 19 | 0 |
| tickets/*.json (gf-*, t-01) | 12 | 12 | 0 |
| **Total** | **321** | **311** | **10** |

Result: **311 of 321 plan tickets landed; 10 did not.** 5 of the 10 are the superseded Swift M2 (SUPERSEDED, not
missing). The other 5 are all "acceptance / golden QA" tickets, so **no feature ticket from any plan JSON is missing.**
Classification totals: LANDED 311 (of which 10 are Swift M2 tickets that landed and were then retired by M0c / M2-go),
SUPERSEDED 5, MISSING 5, DEFERRED 0 (as plan tickets; deferrals are below), LANDED-UNDER-OTHER-ID 0, UNCLEAR 0.

Plan notes: M5 ids m5-29 (health metrics, moved to M13 #6) and m5-34 (merged into m5-35) were removed from the plan on
purpose and are not counted. m5-24 (decay statistics, PO deferred to v1.1 in the audit) was nevertheless built and landed.
Handoff `Status:` lines are stale for many landed tickets (still "in progress"/"handover"); commits were used as truth.
Landed with a caveat: m6b-28 (reader UI goldens: suite written, NOT run to the end, handoffs/m6b-28.md), m7a-13 and
m6b-08 (landed after "blocked on lint-stubs" notes), mp-14 (blocked note on a red master test), b2-31b (gate not run).

## 2. Non-landed plan tickets

| Ticket | Plan | Title (short) | Class | Evidence | Size |
|---|---|---|---|---|---|
| m2-05 | M2 | Git discovery, lazy-fetch probe (Swift) | SUPERSEDED | M2.json `superseded_by: M2-go`; AM1 Go core; branch `m2/05-git-discovery-facts` never landed, Go equivalent m2-go-07 | M |
| m2-12 | M2 | Volume classifier, polling, dataless (Swift) | SUPERSEDED | m2-go-13 (volumes); branch `m2/12-volumes-dataless` unlanded | M |
| m2-13 | M2 | RepositoryRegistry actor (Swift) | SUPERSEDED | m2-go-18 repository-registry | M |
| m2-14 | M2 | Git topology ingest (Swift) | SUPERSEDED | m2-go-19 git-ingest | M |
| m2-15 | M2 | M2 acceptance (Swift) | SUPERSEDED | m2-go-20 acceptance; PROGRESS "M2 in Go ... tag m2-go, `make accept-m2` all PASS" | M |
| m4-34 | M4 | M4 acceptance in a fresh clone (accept-m4, accept-m3b, accept-m2, no SCAFFOLD, timings) | MISSING | No commit, no handoff, no decisions/m4-34-*. lead-handover-2026-11-27.md line 65: "m4-34 ... after the test pass". `make accept-m4` target exists; m4-33 landed. No `m4` tag. | M |
| m5-37 | M5 | M5 acceptance + `make perf-m5` PERF-WARN list | MISSING | No commit, handoff or decision file; no `m5` tag. `accept-m5`, `perf-m5` targets exist; m5-36 (invariants) landed. | M |
| m7a2-07 | M7a2 | Today golden screenshots + design QA (TodayGolden, 4 appearances x 2 sizes, en-XA, RTL, menu bar) | MISSING (PO-paused) | No commit. Held back on purpose: UI runs take the PO's screen, so the UI pass was deferred (lead-handover-2026-11-27.md l.58-61). Today was later rebuilt as the Briefing (qa-14), so the card golden is stale; audit decides its fate (uit-NN, design/plans/ui-tests-audit.md). Note: A8 snapshot rule says RTL deferred. | L |
| m7a2-08 | M7a2 | M7a whole-milestone acceptance | MISSING (PO-paused) | Worktree `m7a2-08` kept, status paused "on purpose" (lead-handover-2026-11-27.md l.59; m89 handover l.143 "PO-paused"). PROGRESS M7a boxes still unticked; check 9 (by-hand pass) waits on PO. | M |
| mp-18 | MP | MP acceptance + try-real human check + PERF-WARN summary | MISSING | No commit/handoff. lead-handover-2026-11-27.md l.65: "after the test pass". `accept-mp` target exists; mp-01 handoff warns its regex also matches a skipping test. Dogfood acceptance done separately as lead-45 (d6f06c65 "mp-dogfood-acceptance"), which is not the same check list. | S |

Spot-check: the five MISSING ones were confirmed absent with `git log master` (subject, body, trailers), `handoffs/`, `decisions/` and PROGRESS.md.
All of them are verification-only tickets; the code they verify exists (accept-* make targets, engines, screens).
No M4/M5/M6b/M7a/MP/M89/TQ feature ticket is missing.

## 3. Other planned work outside design/plans/*.json that did not land

These are tickets named in design notes or handovers (they have no plan JSON, so the first-pass scan above does not see them).

| Ticket | Where planned | Title | Class | Evidence | Size |
|---|---|---|---|---|---|
| nav-05 | design/ideas.drill-in-navigation.md s12; handoffs/lead-6a-handover-2026-11-28.md l.31 | Deeper drill (card on a System page replaces the right side) | MISSING | "no commit on master, so all of section 2 is still open" | M |
| nav-06 | same | Systems Map node -> page flight | MISSING | same | M |
| nav-09 | same | Documents Cards drill into the reader; breadcrumb Documents > Title | MISSING | same | M |
| nav-10 | same | Findings full-width cards, drill into pp-04 item view, remove empty pane | MISSING | same | M |
| nav-11 | same | Agents lenses on the drill-in | MISSING | same | S |
| nav-12 | same | Tests, renders, keyboard and VoiceOver pass for drill-in (owed by nav-01/02/03/04/07/08) | MISSING | same | L |
| nd-03 | handoffs/lead-handover-2026-11-28-nd.md (queue) | Four product bugs found by uit-01 (sidebar "Checking main", etc.) + Remove-button safety | MISSING | queue item 3; only nd-01 (721b55d4) and the first commit of nd-02 (8002cb66) landed | M |
| nd-04 | same | Proposals part 1: Undo of Apply, live proposals topic, Today cards incl. All repositories | MISSING | queue item 4; m89 handover s3 item 5; also BUILD_PROMPT M8 acceptance "Undo restores the pre-image" | L |
| nd-05 | same | Session receipts on Today (new card kind) | MISSING | queue item 5; receipts only on Agents page | M |
| nd-06 | same | On-device AI follow-ups: availability on wake, narrative in All repositories, one-liner inside the card | MISSING | queue item 6 | M |
| nd-07 | same | CLI `plumb impl-for`, links on first launch, Connect pane writes config after confirmation | MISSING | queue item 7 | M |
| nd-08 | same | MCP spec deltas (get_context sections, get_history per-commit, impact gate...) + two skipped golden transcripts | MISSING | queue item 8 | M |
| nd-09 | same | Repositories pane follow-ups (Advanced, Scope menu "Not indexed / Index now") | MISSING | queue item 9 | M |
| nd-10 | same | Proposals part 2: 3-way merge, rejected proposals feed prior_matches, register_idea and verify tools | MISSING | queue item 10 | M |
| nd-11 | same | `plumb check --base / --headless / --index-dir` | DEFERRED to v2 | PO decision 2026-11-28 10:40 (lead-handover-2026-11-28-nd.md l.32; m89 handover s3 item 4) | L |
| nd-12 | same | Go bugs found by the gate, five tests skipped with the bug named | MISSING | queue item 12; handoffs/nd-01.md | M |
| uit-06 | same, nd-briefs.md brief 1 | Mac UI test rerun on current code, fix findings (uit-02..05 landed as three "uit-02: ui-tests-run" commits) | MISSING | brief ready, no agent started | L |
| ag-01 | design/plans/agents-m8.md | Always-on dogfood LaunchAgent | CUT (PO) | Dogfood on this repo disabled by PO (62706009, memory plumb-project-state) | S |
| ag-02 | agents-m8.md | Core read tools | LANDED-UNDER-OTHER-ID | m89-05 (d01b165e) | - |
| ag-04 | agents-m8.md | Receipts + Agents list | LANDED-UNDER-OTHER-ID | m89-08 (da19699c) + m89-11 (ddfcdae7); host wiring finished in nd-02 (8002cb66); receipts on Today still open (nd-05) | - |
| ag-05 | agents-m8.md | CLI basics | LANDED-UNDER-OTHER-ID | m89-07 (0ea9af25) + m89-13 | - |
| ag-06 | agents-m8.md | Use it ourselves: snippet in CLAUDE.md and briefs | DEFERRED/CUT (PO) | dogfood wiring OFF (PO, committed as `.mcp.json.disabled`) | S |
| ix-03 | (id never appears in indexing-scale.md) | - | n/a | step list goes ix-02, ix-04, ix-05; ix-03 was not planned | - |
| ix-04 | design/plans/indexing-scale.md step 4 | Real documents + findings from the tip tree; history walk becomes P3 backfill | MISSING | no commit; "after lead-84"; b2-08 only partly covers (first publish 2.1 s, but d_ ids still wait for full history) | L |
| lead-84 | indexing-scale.md step 3 | Incremental overlays: worktree inherits base's derived rows | UNCLEAR / PO-PAUSED | m89 handover: "lead-84 ... PO-paused"; worktree kept; lead-77 overlay-derive-reuse landed (510e01f8) but not the full plan | L |
| indexing-limits.md | design/plans/indexing-limits.md | History depth limits, "prioritise", index-more-commits control | DEFERRED | header: "saved for later (PO 2026-11-27) ... Not scheduled" | L |
| b2-35 | lead-backlog.md l.228 (outside repo) | Indexing bar stays when done: green check "Index up to date" | UNCLEAR | queued, no commit, no handoff; later lead-123/126 reworked the panel | S |
| b2-49 | lead-backlog.md | Perf bench (xctrace, ~1000 findings) | DEFERRED | "PO: performance LATER (b2-49 stopped before any commit)" | L |
| b2-50 | lead-backlog.md | Tests | SUPERSEDED | "PO: tests LATER (b2-50 stopped)"; became TQ.json (tq-01..06) | - |
| WP7 (gf) | design/plans/greenfield-detection-report.md s4 | Open on the checked-out branch, not the default branch | MISSING (awaits PO yes) | handoffs/lead-handover-2026-11-28-greenfield.md "WP7 ... only work package not built"; there is deliberately no WP3 and so no gf-03/gf-07 ticket | M |

Greenfield open items (not tickets): "Not built yet" list capped at 8 without saying so; "Subsystem topic around" wording in
Competing-sources items; TestM5Briefing 332/300 tokens (pre-existing). See that handover s4.

## 4. v1 scope that no plan covered at all (V1-SCOPE-AUDIT.md, PLANNING-BRIEF.md, BUILD_PROMPT M-sections)

The audit itself says every milestone after M8 "has no plan yet" (unplanned: M7b, M7c, M9, M12, M13). Since then M89 planned
M8 core + M9. What still has no plan JSON and no ticket:

| Item (v1 per audit/BUILD_PROMPT) | Status |
|---|---|
| **M7b Knowledge screens** and **M7c Activity/Agent Context/search/settings/onboarding** | No plan JSON. Built ad hoc through b2-* (about 50), pp-* (19), qa-*, nav-*, ui-*, sys-* tickets from `~/plumb-scratch/lead-backlog.md` (outside git). No M7b/M7c acceptance run: state-matrix completeness test (`StateMatrix.yaml`), FTS p95, "renders with AI off and cache deleted", `make ui` all unproven; first-run aha card <= 20 s unchecked. |
| M8 live check with a real client (`claude -p` lists plumb tools, transcript in PROGRESS) | In M8 acceptance; M89 has no acceptance ticket; hooks/spool exactly-once, Apply refuses on base mismatch/Undo (Undo not built, nd-04) not verified as an acceptance run. |
| M9 acceptance (AI-off suite, replay eval gates §11.12, cache hit > 90 %, on-device cost) | No ticket. m89 handover s3 item 3 "on-device cost not measured". |
| M12 performance pass (single deliberate pass on a quiet machine, over `.build/perf-warnings.jsonl`) | No plan. |
| M12 privacy pane + egress log; diagnostic bundle; copy review; localisation completeness + pseudo-loc run; app icon (done: qa-11) | Only icon landed. A "Diagnostic bundle" command-registry entry exists, no egress log found in grep. No ticket. |
| M12 thin signed + notarised DMG with Sparkle (needed before early users); profile-expiry check; V58 | `scripts/release.sh` exists from M0c era; no Sparkle, no appcast, no ticket. Waits on Developer ID (PROGRESS "Waiting on a human"). |
| M13 #1 Refusal Report | LANDED (b2-30, `refusals.analyse` op, RefusalReport tests). |
| M13 #8 impact simulation UI ("remove trim_gateway.cpp" lists 6 refs) | Engine (m5-21) exists; no UI ticket. |
| M13 #2 #3 #4 #6 #9 (after funding), #5 #7 #10-#14 (v1.1) | No plans (by PO order). #3 `plumb check` partly built in m89-07 without `--base`/headless (deferred v2). #4 hybrid search + Ask, #9 `explain_constraint`, #6 Quality Report: nothing found in code (only command-registry stubs). |
| Spec says "seams stay" items | Hosted AI, M10/M11 (deferred by PO). |
| Human gates | goldens approval (`make approve-golden`), real-device checks, floor-hardware numbers, golden screenshots queued: none done. |
| MCP extended: 5 tools deferred to v1.1 (find/impl/ideas/register_idea/query/verify) | By PO order, B3. m89-05 shipped 13 core + 3. |

## 5. PROGRESS.md and the roadmap

PROGRESS.md is **stale**: last committed 2026-11-26 (lead-43 "progress-m3b"); header still says "Current milestone: M2 in progress ... Last updated 2026-11-13"; the
"Next step" (2026-11-25 ~17:00) says M3b part 1 and M6b are running and M4/M5 are not launched. Its checkboxes tick only: M0, M1, M0b, M6a, M2 (Go), M3a, M3 (M3a+M3b).
Everything after has not been ticked although the work landed. Git tags exist only for m0, m0b, m0c, m1, m2-go, m3a, m3b, m6a. There are no tags or acceptance records for m4, m5, m6b, m7a, mp, m89.

Real state from git/handoffs (my reading, not PROGRESS):

| Milestone | State |
|---|---|
| M0, M0b, M0c, M1, M2-go, M3a, M3b, M6a | COMPLETE with acceptance recorded (verifier runs, tags) |
| M4 | All 33 build tasks landed; m4-34 acceptance not run |
| M5 | All 34 build tasks landed (incl. decay stats); m5-37 acceptance + perf not run; known: TestM5Briefing 332/300 |
| M6 (M6b reader + design system) | 30/30 landed incl. m6b-29 acceptance; reader UI suite not run end to end (m6b-28); goldens not human-approved |
| M7a | 16/16 + m7a2 6/8; whole-milestone acceptance and Today golden outstanding (PO-paused) |
| MP | 22/23; mp-18 acceptance missing; make try-real used by PO |
| M8a | COMPLETE (dogfood slice, 6/6) |
| M7b + M7c | PARTIAL / unplanned: screens built ad hoc (b2/pp/qa/nav); drill-in nav 6 tickets missing; no acceptance |
| M8 core + M9 | LANDED (M89 15/15, 2026-11-28); not seen on screen fully; follow-ups nd-03..nd-12 open; nd-02 partly landed |
| M10, M11 | DEFERRED by PO to after v1.0 |
| M12, M13 (except #1), M14 | NOT STARTED |
| Side tracks | SITE 6/6, TQ 19/19 (tests owed), greenfield gf 11/11 + WP7 awaiting PO |

**What the progress files say next:** PROGRESS.md "Next step" is obsolete (2026-11-25). The freshest guidance is
handoffs/lead-handover-2026-11-28-nd.md "START HERE": (1) start UI agent uit-06 (rerun all Mac UI suites, land via nd-merge.sh), (2) start Sonnet agent to finish the Swift gate (nd-02) then queue nd-03.. one at a time, (3) PO must answer WP7. And lead-handover-2026-11-27.md: m4-34 and mp-18 "after the test pass".

## 6. Milestones with no plan yet

Roadmap per design/APP_DESIGN.md §16 (lines ~5845-5870) and design/BUILD_PROMPT.md §6 (lines ~295-400). Build order set by PO 2026-11-26:
M4 > M5 (+MP) > M7b > M7c > M8 core > M9 > M13 #1 > demo hardening; after funding: notarised DMG + Sparkle, M13 #8 #2 #3 #4 #6 #9, then the companion (M10+M11), then v1.1.

| Milestone | Scope (from the spec) | Plan JSON? | Status |
|---|---|---|---|
| M7b Knowledge screens (§4.5.4-4.5.8, 4.5.15-16) | Documents, Findings + Safe to archive, Systems + System page, Decisions, Ideas; state-matrix snapshots light+dark; FTS p95 <= 30 ms; AI-off + cache-deleted render | none | built ad hoc (b2/pp/nav); acceptance + drill-in finish owed |
| M7c Activity, Agent Context, search, settings, onboarding (§4.5.1-2, .10, .12-.14, .18, .21, .23) | First run + aha card <= 20 s, Briefing, Timeline/Change Report, Agents, palette, Repository page, Settings panes, six goldens | none | built ad hoc; acceptance owed |
| **M9 acceptance** | AI-off suite, replay evals, cache hit > 90 %, Why? shows model/route/prompt, `make eval-device` by human | M89 builds it, no acceptance ticket | owed |
| **M10 Companion over LAN** (§6, §7.1-7.3, 7.5-7.7) | Universal iOS app, 5 tabs, QR+SAS pairing, mTLS NW transport, manifest/delta sync, blob store, commands A2-A6 with outbox, handoff, App Lock; pair < 30 s, revoke < 1 s | none | DEFERRED after v1.0 (PO); iOS code is only the M0 scaffold |
| **M11 Away Access** (§7.4, D-SIGN) | CKSyncEngine mirror, AES-GCM + HPKE, opaque HMAC names, device-signed commands, invariant #14 | none | DEFERRED to v1.1+/with M10 |
| **M12 Performance, polish, release** (§5.10, §8.7, §14, §6.9) | One perf pass on `large` profile over PERF-WARN ledger; app icon (done qa-11); motion polish; copy review; localisation + pseudo-loc; privacy pane + egress log; diagnostic bundle; Sparkle appcast; notarisation; profile-expiry check; six goldens approved by human; zero SCAFFOLD; `make release-check` | none | NOT STARTED. Needs Developer ID, Xcode 27 install (PROGRESS "Waiting on a human") |
| **M13 Ship-if-green** (§3.4 order) | #1 Refusal Report (done), #8 impact simulation UI (v1.0 if green), #2 session review, #3 `plumb check` headless + CLI tarball + formula + pre-push, #4 hybrid search + Ask, #6 Quality Report (+ health metrics, was m5-29), #9 explain_constraint (after funding), #5 Learn lens, #7 claim judgement, #10 widgets, #11 Spotlight/App Intents, #12 annotations export/import, #13 Alignment, #14 remaining Should rows | none | only #1 landed |
| **M14 Local HTTP Knowledge API** (v1.1) | Hummingbird on 127.0.0.1:47821, off by default, bearer tokens + `plumb auth`, scopes, SSE, endpoint.json | none | Post-1.0 (PO confirmed v1.1) |
| Other post-v1 | Time Machine / historical as_of, 5 deferred MCP tools, SubagentStart/Stop and PreToolUse guard hooks, topic grouping + intent AI, Linux/Windows plumbd installers (v2), Homebrew cask, in-app Index Inspector | none | v1.1/v2 by PO |

Note: the task prompt's "M10..M13 = App Store, iOS companion" labels differ from the spec: M10 = Companion (iOS), M11 = Away Access, M12 = release (App Store/notarised DMG), M13 = ship-if-green, M14 = HTTP API. App Store submission is part of M12/human gate, and the companion's App Store review is deferred with M10.
