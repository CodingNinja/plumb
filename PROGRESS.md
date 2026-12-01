# Plumb build progress
Current phase: **the finish plan, phase 0 (safety baseline); phase 1 (dogfood) was dropped by the PO on 2026-11-29** · Last updated: 2026-11-29 · Plan: `design/plans/finish-plan-2026-11-28.md` (tickets fp-01..fp-66) · Evidence: `design/plans/finish-audit-2026-11-28/` (five audits of master 4806c4ca) · PO answers: `decisions/0004-finish-plan-po-answers-2026-11-28.md`.

The milestone checklist further down is kept as history and its evidence is not deleted. Where it disagrees with this section, this section is right.

## Where we are (2026-11-28, from the finish audits)
- **The planned tickets are done.** 311 of 321 tickets in the plan files landed (`audit-plans.md` section 1). The ten that did not: five old Swift M2 tickets that the Go core replaced on purpose (see "Superseded: old Swift M2 tickets" below), and five acceptance or golden-screenshot runs (m4-34, m5-37, m7a2-07, m7a2-08, mp-18). No feature ticket from any plan file is missing.
- **The open work sits outside the plan files:** handoffs, the not-done queue (nd-02 to nd-12; only nd-01 and part of nd-02 landed), the drill-in navigation tickets (nav-05/06/09/10/11/12), and two milestones built ad hoc with no plan file (M7b, M7c).
- **Nothing has been verified end to end on screen.** About 8 of 46 UI audit rows are green. The Swift test targets show roughly 350 PlumbKit and 313 PlumbShell failures, mostly snapshots nobody has reviewed. The Go suite has not had one clean full run since the last fixes.
- **v1 features still missing:** Undo of Apply on proposals; ledger export and import (being built by session markdown-doc-app-66, tickets an-NN); the secret scanner; Add Repository for several repositories at once and the first-run "Understand this repository" briefing; the Repository page; four Settings panes that are still text only; session receipts on Today; several CLI and MCP gaps.
- **The release itself (M12) had no plan** before the finish plan: performance pass, privacy pane, diagnostic bundle, Sparkle updates, notarised DMG, Help page and feedback address, deploying the site. M12 waits on a Developer ID (PO question Q4).
- **Plumb cannot yet be used safely on this repository** (`audit-dogfood.md` section 1): the user-wide hooks send this repo's file paths to the installed daemon; our 567 `decisions/*.md` files produce no decision records; commit messages produce junk "accepted" decisions; Plumb treats its own test fixtures as project documents; about 1,000 of 1,263 findings are noise about unlinked files. Phase 1 of the finish plan fixes these.
- **Decisions already made (PO, 2026-11-28):** a separate dogfood daemon (Q1); three agents at once, GO + MAC + UIT (Q2); a full Timeline in v1 (Q3). Still open: Q4 (Developer ID, feedback mailbox, early-access endpoint) and Q5 (leftover branches and worktrees).

## State of each milestone (git and handoffs, 2026-11-28)
| Milestone | State |
|---|---|
| M0, M0b, M0c, M1, M2 in Go, M3a, M3b, M6a | Complete, acceptance recorded (verifier runs, tags m0, m0b, m0c, m1, m2-go, m3a, m3b, m6a) |
| M4 | All 33 build tasks landed; acceptance m4-34 not run; no `m4` tag |
| M5 | 34 build tasks landed (including decay statistics); acceptance and perf run m5-37 not run; no `m5` tag. The `TestM5Briefing` token overrun is fixed (see "Marked done by the finish audit") |
| M6 (reader + design system) | 30 of 30 landed; the reader UI suite was never run end to end (m6b-28); goldens not approved by a human |
| M7a | 16 of 16 plus m7a2 6 of 8; Today golden m7a2-07 and whole-milestone acceptance m7a2-08 are outstanding (PO-paused; Today was later rebuilt as the Briefing) |
| MP | 22 of 23; acceptance mp-18 not run |
| M8a | Complete (6 of 6) |
| M7b, M7c | Built ad hoc with no plan file (b2, pp, qa, nav tickets); drill-in navigation (6 tickets) and acceptance still owed |
| M8 core, M9 | Landed (M89, 15 of 15, 2026-11-28); not yet seen on screen; follow-ups nd-03..nd-12 open; nd-02 partly landed; M9 acceptance owed |
| M10, M11 | Deferred by the PO until after v1.0; the iOS code is only the M0 scaffold |
| M12, M13 (except #1), M14 | Not started (M14 is v1.1) |
| Side tracks | SITE 6 of 6; TQ 19 of 19 (tests owed); greenfield gf 11 of 11, WP7 awaits the PO (the finish plan settles it: show the branch that is checked out, fp-29) |

Git tags exist only for m0, m0b, m0c, m1, m2-go, m3a, m3b, m6a. The unticked boxes in the checklist below mostly mean "acceptance not run", not "not built".

## Next step
Run the finish plan in order: phase 0 (safety baseline, fp-01..fp-05), then the rest of the plan. Phase 1 (dogfood) was dropped by the PO on 2026-11-29 (`decisions/df-01-dogfood-removed.md`). The freshest lead guidance is `handoffs/lead-handover-2026-11-28-nd.md` "START HERE". Each ticket: `swairm ticket show fp-NN`. The old "Next step (2026-11-25)" is obsolete and removed; the M3b, M4 and M5 launches it listed all happened.

## Superseded: old Swift M2 tickets (audit item F9, closed)
m2-05 (git discovery and lazy-fetch probe), m2-12 (volume classifier, polling, dataless), m2-13 (RepositoryRegistry actor), m2-14 (git topology ingest) and m2-15 (M2 acceptance) were written for a Swift core. The Go core (AM1) replaced them on purpose: they are **superseded**, not missing, and need no further work.
- Evidence (`audit-plans.md` section 2): `design/plans/M2-plan.md` carries `superseded_by: M2-go`; the Go equivalents are m2-go-07 (git discovery), m2-go-13 (volumes), m2-go-18 (repository registry), m2-go-19 (git ingest) and m2-go-20 (acceptance); branches `m2/05-git-discovery-facts` and `m2/12-volumes-dataless` never landed; the `m2-go` tag records `make accept-m2` all PASS (below).
- Done, verified 2026-11-28 by the finish audit: F9 closed as superseded (audit-plans.md section 2, rows m2-05, m2-12, m2-13, m2-14, m2-15).

## Marked done by the finish audit (verified 2026-11-28)
Each item below was listed as open in a handoff or backlog and found already fixed. Each line names what was checked.
- Done, verified 2026-11-28 by the finish audit: C9 (tq-04 bugs, focus after a removed card; update of a never-added item): fixed in 42227765 (qa-14); the `withKnownIssue` wrappers for both are gone from TriageControllerTests and TodayBriefingModelTests. Origin: `handoffs/tq-04.md`.
- Done, verified 2026-11-28 by the finish audit: C11 (`TestAIFeedQueuesChangedDocs`): fixed in 721b55d4 (nd-01, ai_feed_test.go counts jobs by task); the test passes (`go test ./internal/daemon -run TestAIFeedQueuesChangedDocs`, run 2026-11-28). Origin: `handoffs/search-fix-2026-11-28.md`.
- Done, verified 2026-11-28 by the finish audit: C12 (`TestM5Briefing`, 332 tokens against 300): fixed in 721b55d4 (nd-01, briefing/sessionstart.go and derive/eng_briefing.go); the integration suite including `TestM5Briefing` passes (run 2026-11-28). Origin: `handoffs/lead-handover-2026-11-28-greenfield.md` section 4 item 10.
- Done, verified 2026-11-28 by the finish audit: F12 (stale `PlumbShell/Package.resolved`): committed in 2855eaac (lead-31). Origin: `handoffs/lead-31.md`.
- Done, verified 2026-11-28 by the finish audit: F13 (NSTrackingArea owner without `mouseEntered:`, 38 exceptions in 40 minutes): fixed in 2107a8cc (lead-75); `mouseEntered(with:)` exists at CodeBlockPresenter.swift:136 and ReaderHoverPeekController.swift:72 (PlumbKit/Sources/PlumbRender). Origin: `handoffs/lead-75.md`.
- Done, verified 2026-11-28 by the finish audit: F14 (reopen with no restored window must show a window): 49f68f9b (lead-54); `applicationShouldHandleReopen` at clients/apple/mac/Sources/App/AppDelegate.swift:100. Origin: the lead backlog.
- Done, verified 2026-11-28 by the finish audit: F15 (catalog keys `highlight.previous.help` and `tab.about.help` missing): both present, in PlumbRender ReaderThread.xcstrings:478 and ReaderInspector.xcstrings:1790. Origin: the lead backlog.



## Header history
The header written 2026-11-13 and last edited 2026-11-26 said: "Current milestone: M2, in progress, workflow run wf_be2c91e9-fab started 2026-11-13 (wf_994952f4-899 was stopped at once by the disk pause; the run lost agents to a login/Cloudflare outage and was resumed twice), generic milestone runner design/plans/M1.workflow.js, plan design/plans/M2-plan.md, 15 tasks, parallel 3. M1 done (tag m1)." M2 finished in Go (tag m2-go, 2026-11-25). Lead tooling from the 2026-11-25 next-step note: `~/plumb-scratch/watch-asks2.sh`, `~/plumb-scratch/reap-zombies.sh --loop 1200`, `~/plumb-scratch/po-notices.md`; rules: README rule 13 (wait with tools/agents/job, never in a loop), lessons.md rule 9. Resumed 2026-11-25 12:32 after the VS Code restart (handoffs/lead-handover-2026-11-25.md).

## Milestones
- [x] M0 Bootstrap + spikes (§16 M0, §8.4–§8.10)
  - [x] `make bootstrap && make test` green from a fresh `git clone` of this repo into a temp dir. — fresh clone into a temp dir: bootstrap, test (44 package + Mac + iOS) and lint all exit 0
  - [x] Both apps launch, with Debug entitlements and ad-hoc signing, to a minimal window marked `SCAFFOLD(M7a)` / `SCAFFOLD(M10)`, with no AMFI kill. Check with `log show --last 2m --predicate 'process == "Plumb"'`. — Mac: ran under `open`, no AMFI kill in `log show`; iOS: launched in the simulator (screenshot taken)
  - [x] `make spike-hook` p95 **< 30 ms** cold (SessionStart < 50 ms). Record the machine. If it misses, **stop and redesign the hook before M1**. — p95 6.8-7.3 ms on an M1 Max (not the M2 floor machine)
  - [x] `make lint` **fails** on a planted `Color(red:)` and on a planted concatenated UI string, then passes once they're removed. — planted `Color(red:)` and concatenated string both fail, pass once removed
  - [x] A pseudo-localised launch (`-AppleLanguages "(en-XA)"`) renders. — launched and stayed running; no screenshot and almost no localised strings yet, so weak evidence
  - [x] The `SecIdentity` spike works on the macOS host and on the iOS simulator; the peer-check spike accepts our signed client and rejects an unsigned one (or logs the Debug skip). — PlumbCompanionTests (macOS) and clients/apple/ios/Tests (simulator, ad-hoc signed); PeerCheck accepts /usr/bin/nc, rejects the unsigned test process
- [x] M1 Entropy generator (§15.4)
  - [x] `make fixtures` twice gives an identical tree hash **and** identical `git log --format=raw` output. — fixtures-check: two cold runs and a cache hit agree on every hash and `git log --format=raw`, all 5 profiles
  - [x] `small` generates in ≤ 5 s; `git fsck` is clean on every generated repo. — 3.49 s cold (`--no-cache`), M1 Max, idle machine (an earlier 5.0-5.5 s run was at load average ~50: CPU time ~1.2 s)
  - [x] `expectations.json` lists every planted defect with scenario, rule, path, line, severity, basis and default_state, and spot-checks match the files (for example `docs/architecture-final-v2.md` exists and has the most inbound links). — 45 findings, all 7 fields present, lines/needles match the files (verifier, fresh clone)
- [x] M0b Go core bootstrap + spikes (AM1 §4, §5, §10) — tag `m0b`, verifier run wf_5532a3b2-c3a (2026-11-25)
  - [x] `make test-backend`, `make lint-backend`, `make cross-backend` green and included in `make test` / `make lint`. — fresh clone, all exit 0
  - [x] Our analyzers catch engine `time` import, unsorted map range, writes outside store packages, `encoding/json` v1. — first three by analysistest; the json v1 ban is a golangci depguard + forbidigo rule (decisions/m0b-02-analyzers.md), proven by the verifier planting an import (rejected). Lead accepted the wording gap.
  - [x] `plumbd` WebSocket on the Unix socket: 4409, 4408, hello with the hardcoded account, ping, account.get, resumed `system.ticks`; conformance transcripts pass.
  - [x] Swift `PlumbClient` hello, ping, resumed subscription against real `plumbd` (`make test-apple-pkg`). — 36 tests in 6 suites
  - [x] V51–V53, V56–V59 resolved; Go hook cold p95 recorded. — see Measured budgets; V57 idle re-measure and V58 Developer ID half pending (Waiting on a human)
- [x] M6a plumb.v1 contract v1.1 + demo backend (design/plans/M6a-plan.md) — tag `m6a`, verifier run wf_a7cea202-ee7 (2026-11-25): demo serves every catalogue op, conformance -count=3, demo exports current, fixtures-demo 7.1 MB, make test + make lint green in a fresh clone. `make demo` runs plumbd -mode demo.
- [x] M2 in Go (design/plans/M2-go-plan.md) — tag `m2-go`, verifier run wf_352f3b15-99b (2026-11-25): `make accept-m2` all PASS, no skips (topology, invariant #3 both fsmonitor variants, #11 no lazy fetch, storm 10k touches -> 1 job in 2.35 s, relaunch replay, relocate without re-index); contract suites and column classification pass; cold ingest small/telltale 7.2 s. The literal "database/sql outside store" grep matches only forbidden-import string lists in two tests (depguard is the real rule); accepted. Git + watch + stores (§9, §10.1, §10.2, §10.17). The four boxes below were unticked by mistake; `make accept-m2` all PASS covers each (corrected 2026-11-28 by the finish audit).
  - [x] On the fixture, all commits, worktrees and refs are indexed.
  - [x] The `.git` invariant (§15.3 #3) is green with `core.fsmonitor` unset and with it set to `true` and no daemon running.
  - [x] The **partial-clone no-network invariant** (#11) is green: zero promisor accesses, and `blob_unavailable` rows appear.
  - [x] A storm of 10k file touches collapses to one reconcile; relaunch replays FSEvents since the last event id; a renamed repo folder is relocated through its bookmark without a re-index.
- [x] M3a pure content pipeline (design/plans/M3a-plan.md) — tag `m3a`, verifier run wf_92a1360e-9ed (2026-11-25): every M3a acceptance check passed in a fresh clone (148/148 fixture docs parsed, anchor parity, edge content, non-Markdown, manifest facts, determinism, render tree, purity; CGO_ENABLED=0 suite green); 5k-line parse 28-35 ms, render ~10 ms. The full gate was red on TestFactsBareWithWorktrees (testsupport.Sandbox rewrote a `/var` prefix inside `/private/var` paths); fixed by lead-10 (2814b40), then `make fixtures && make test-backend` green in a fresh clone under $TMPDIR.
- [x] M3 Markdown + adapters + snapshots + identity (§9.1.1–§9.1.2, §10.3, §10.4) — M3a tag `m3a`; M3b tag `m3b` (2026-11-26, 29 tasks; acceptance green in a fresh clone by lead-35 at 98ba966: accept-m3b, accept-m2 twice, test-backend, lint-backend, cross-backend). Sandbox now refuses fixture links that lead outside the copy.
  - [x] All 148 fixture docs are parsed with sections, anchors, links, mentions and frontmatter.
  - [x] Branch and worktree snapshots match the "Not yet in main" expectations; `renameRewrite` lineage is linked; `agentBurst` is detected.
  - [x] Invariant #7 (incremental = cold, 200 seeded edits) is green.
  - [x] **All four history-rewrite scenarios keep 20/20 judgments**, each with the right `doc_aliases.reason`.
  - [x] The `edge` profile produces **zero false High findings**, and the byte offsets in fix prompts match the original files.
- [ ] M4 Deterministic engines I, L1/L2 (§8.6, §10.0, §10.5–§10.7, §10.12)
  - [ ] Per-rule precision and recall against `expectations.json`: integrity rules exact; others P ≥ 0.95 and R ≥ 0.90.
  - [ ] The freshness golden JSON matches the §10.6 worked example; `architectureFamily` makes v2 the **Source of truth (inferred)**; `brokenLinks` gives exactly 4 observed findings with suggestions.
  - [ ] **Rebuild-twice is byte-identical over L1 + L2** with a fixed clock and ledger seed; with `as_of + 1 day`, only L2 changes; deleting the ledger leaves L1 unchanged (#1).
  - [ ] The no-finding-without-evidence (#8), suppression-precision (#12) and acyclic-engines (#15) invariants are green.
- [ ] M5 Deterministic engines II (§10.8–§10.19)
  - [ ] Every fixture expectation for these scenarios is met, including the deterministic parts of `premiseRefusal`.
  - [ ] The `EngineTrim` capsule is ≤ 1,500 tokens and contains the planted must-include facts.
  - [ ] `check_prior_decisions("use Redis for rate limiting")` returns **ADR-0007 top-1 in < 300 ms**.
  - [ ] The gate warns on the `qualityGate` range and passes the `Docs-Not-Needed:` trailer range.
  - [ ] Invariants #16 (sanitiser) and #17 (refutations stick) are green; `make eval-replay` deterministic suites are green.
- [ ] M6 Reader + design system (§4.5.9, §5, §10.3)
  - [ ] A 5k-line doc reaches first paint in **≤ 150 ms**.
  - [ ] Snapshot tests for every reader element in **4 appearance modes** (light, dark, Increase Contrast, Reduce Transparency).
  - [ ] Verify writes the ledger lockfile and resets the pins; `validity` flips to drifted when a locked file changes.
  - [ ] The Mermaid fixture renders light and dark PDFs; the reader measure is ≤ 560pt at 15pt; the body is SF Pro 15/24 on `bg.reader`.
  - [ ] The accessibility audit is clean; Reader screenshots are captured and QA'd (§7), and the golden is queued for human approval.
- [ ] M7a Mac shell + Today (§4.2–§4.5.3, §4.7, §4.8, §4.10–§4.12) — part 1 (design/plans/M7a-plan.md) 16/16 landed, verifier run wf_1bd41991-cba: make test + lint + cross-backend green in a fresh clone; checks 1-6, 8, 10 ok; check 7 fixed by lead-14 (false positives); check 9 (by-hand pass) waits on the PO. Part 2 = M7a2.
  - [ ] A UI test triages 5 items by keyboard in < 1 min.
  - [ ] The triage-key inertness test is green; a UI test enumerates and exercises every menu item and shortcut.
  - [ ] The quiet-start banner shows the held count.
  - [ ] A 7-day simulated run never exceeds the caps (≤ 2 real-time per repo per day, ≤ 4 overall, 1 per rule per repo per hour, one digest, never `.timeSensitive`).
  - [ ] `make ui SUITE=Today` is green; Today screenshots are QA'd and the golden is queued.
- [ ] M7b Knowledge screens (§4.5.4–§4.5.8, §4.5.15–§4.5.16)
  - [ ] Every state-matrix cell for these screens has a snapshot.
  - [ ] FTS p95 ≤ 30 ms.
  - [ ] Every screen renders with AI off and `cache.sqlite` deleted.
  - [ ] `make ui SUITE=Knowledge` is green; System page screenshots are QA'd and the golden is queued.
- [ ] M7c Activity, Agent Context, search, settings, onboarding (§4.5.1–§4.5.2, §4.5.10, §4.5.12–§4.5.14, §4.5.18, §4.5.21, §4.5.23)
  - [ ] First run on the fixture shows the aha card (agent files) in **≤ 20 s**, with exactly one alarming card.
  - [ ] Every screen's empty, loading, partial, error and AI-off cells are covered by snapshots, and the `StateMatrix.yaml` completeness test is green.
  - [ ] `make ui` and `make lint` (all §5.12 design gates) are green.
  - [ ] First run and Briefing screenshots are QA'd and their goldens queued.
- [ ] M8 CLI + MCP + hooks + spool (§8.3, §12)
  - [ ] `make test-mcp` golden transcripts pass. MCP launched from the `../telltale-wt-can` cwd and via `roots/list` returns worktree knowledge; a per-call `repo_path` overrides a wrong cwd; `get_context` stays within budget.
  - [ ] **Hook p95 < 30 ms** (SessionStart < 50 ms, PreToolUse < 300 ms). PreToolUse denies a duplicate of an authoritative doc and **fails open** when the app is killed. Events spooled while the app is closed are ingested exactly once.
  - [ ] Apply refuses on a base-blob mismatch, and Undo restores the pre-image. `plumb auth new --scopes annotate` without the app UI fails. Remove integrations leaves no Plumb entries.
  - [ ] **Live check with a real client:** run `claude mcp add --scope user plumb -- ~/.local/bin/plumb mcp --repo auto --tools core` (V19 flags). From the fixture repo, a non-interactive `claude -p` session lists the plumb tools and gets a real `get_context`/`search` answer. Record the transcript excerpt in `PROGRESS.md`. If Claude Code isn't installed, note it under "Waiting on a human" and rely on the golden transcripts.
- [ ] M9 Intelligence on-device (§11)
  - [ ] The AI-off suite is green; replay evals meet the §11.12 gates.
  - [ ] Cache hit rate > 90% on a branch switch; no main-thread hang > 250 ms during backfill.
  - [ ] Every AI item shows model, route, prompt and date in Why?; Router activity lists every call with **0 bytes sent**.
  - [ ] Run `make eval-device` if this Mac has Apple Intelligence; otherwise list it under "Waiting on a human".
- [ ] M10 Companion over LAN (§6, §7.1–§7.3, §7.5–§7.7)
  - [ ] The Mac app and the simulator pair (scan path, or the text-code path in the simulator) in **< 30 s**, and a wrong-pin peer is rejected.
  - [ ] A 150-doc repo syncs in < 3 s; a Mac edit shows on the phone in < 2 s; an index rebuild causes zero body re-downloads.
  - [ ] Revoke → access fails within 1 s and the cache is wiped on next contact. A regenerated Mac identity → the phone shows Re-pair, not a wipe.
  - [ ] An offline command applies exactly once after reconnecting (fuzz with duplicate delivery). Invariant #13 (companion cannot change truth) is green.
  - [ ] The renderer parity corpus and the iOS accessibility audit are green; `make test-ios` and `make ui-ios` are green.
  - [ ] Companion Today screenshots on iPhone 17 Pro and iPad (light, dark, Dynamic Type Large, AX3, AX5) are QA'd and the golden is queued. AWDL with Wi-Fi off-network goes under "Waiting on a human" (real devices).
- [ ] M11 Away Access (§7.4, D-SIGN)
  - [ ] Invariant #14 is green (§15.3): bad signatures, revoked devices, too-old epochs, replayed ids, future `issued_at`, signatures bound to another Mac and device A claiming to be B are all rejected; a mirror record forged by another granted device is dropped; deleting a `KeyGrant` never wipes a device; deleting `activity.sqlite` never reopens replay.
  - [ ] Against the in-memory CloudKit fake: with the Mac "asleep", the phone shows a snapshot no newer than the last Mac activity; revoking B leaves A readable while B can't decrypt or have commands accepted; a train-triage applies on the next Mac wake.
  - [ ] A Debug build shows "Away Access unavailable" and LAN still works.
  - [ ] Record the real-CloudKit dashboard inspection (no plaintext titles or paths, no recognisable record names) as a human gate if no team or profile is available.
- [ ] M12 Performance, polish, release (§5.10, §8.7, §14, §6.9)
  - [ ] Every §14 budget is met on the reference corpus. Report each one measured against its budget in `PROGRESS.md`, noting the hardware.
  - [ ] The full invariant suite (#1–#17) and the eval ship gates are green; there are zero `SCAFFOLD` markers.
  - [ ] `make release-check` passes. Run the real notarization and App Store submission if credentials exist; otherwise they go under "Waiting on a human".
  - [ ] All six goldens are captured, QA'd and queued: First run, Briefing, Today with a focused card, Reader with margin pins, System page, companion Today.
- [ ] M13 Ship-if-green (§3.4 order; each item can be dropped to v1.1 by the PO)
- [ ] M14 (post-1.0, v1.1 per §3.3 and §12.3): Local HTTP Knowledge API on loopback

## M1 evidence (2026-11-13)
- 10 tasks landed (9 planned + m1-10 fix), 103 entropy tests, `make test` (44 package + 103 entropy + Mac + iOS) and `make lint` green on a fresh clone at 424ad79.
- Fix round: the first verifier pass failed 'small <= 5 s' under load (5.0-5.5 s); re-measured idle at 3.49 s. m1-04 found the filler wrote into Sources/EngineTrim/ so coChange read 13 of 33; m1-10 made the generator skip it (8 of 10, 3 since).
- Estimated tokens (API prices, no lead): $33.8 for 22 agents; m1-01 (Opus wiring+review+finish) $11.1. The steward report (design/steward/M1.md) was removed with the old agent kit on 2026-11-29; it is in git history.

## M0 evidence (2026-11-13, Apple M1 Max, macOS 26.5.1, Xcode 26.6)
- `swift test --package-path clients/apple/packages/PlumbKit`: 44 tests, 24 suites passed, zero warnings (includes PeerCheck and SecIdentity spikes on macOS).
- `xcodebuild -scheme Plumb build test` (ad-hoc, Debug entitlements): 3 tests passed; `Plumb.app/Contents/Helpers` holds `plumb` and `plumb-hook`.
- `make test-ios` (ad-hoc signed simulator): 3 tests passed, including SecIdentity on iOS.
- Mac app launched via `open`, stayed running; `log show` showed only 'adhoc signed' notices, no AMFI kill. iOS app launched in the simulator; screenshot `design/Renders/m0/ios-launch-light.png` (not committed; Renders is gitignored).
- `make spike-hook` (Release, 500 cold runs per event): PostToolUse p95 7.3 ms, PreToolUse 6.8 ms, Stop 7.0 ms, SessionStart 6.8 ms (gates 30/30/30/50). The M2 floor machine is not this one.
- `make lint` fails on a planted `Color(red:)` and on a planted concatenated string; passes once removed.
- Pseudo-localised Mac launch (`-AppleLanguages (en-XA)`): the app launched and stayed running; no screenshot (Screen Recording not granted to the terminal). The M0 UI has almost no localised strings, so the rendering check is weak; it becomes real at M7c.

## Known issues (symptom · cause if known · plan)
- `TestM2StormCollapses` (tests/integration) flaky under load: "timed out waiting for the storm job; got 10 jobs" in a land gate (lead-10), passed on retry; may also be m3a-24's unexplained gate failure · debounce timing under load ~100 · watch; if it recurs, give it a load-tolerant deadline (timing is only a WARN in shared gates, PO 2026-11-25).
- PlumbShell `SidebarModelTests` waited ~5 s for demo data and failed under load · fixed by lead-09 (30 s deadline). Other suites with fixed short polls are not audited yet.
- Stale SwiftPM caches after a rebase that adds resources ("the bundled file mermaid.min.js is missing") · `swift package clean --package-path clients/apple/packages/PlumbKit` in that worktree.
- Planned follow-ups from the track plans (2026-11-25): (1) M6a's demo render converter (goldmark + chroma in `backend/internal/demo/reader`) is a stand-in; once M3a's render-tree builder (m3a-23) lands, regenerate `fixtures-demo/responses/reader` with the real builder and delete the stand-in and the chroma dependency (an M3b task). (2) M3a's fixture locator (`backend/tests/content/contentfix`) duplicates M2's `testsupport`; merge them in M3b. (3) M6b may ask for callout classification and image bytes ops (deferred by M6a); answer by adding them to the catalogue in a small M6a follow-up task.
- `TestFSEventsBatchSpacingFollowsLatency` (watch, m0b-04) flaky at load ~35: batch spacing 58.7 ms vs a 70 ms floor · wall-clock timing under load · relaxed 2026-11-25 (mean spacing; per-gap only with PLUMB_STRICT_TIMING=1).
- FIXED 2026-11-25: the repeated PlumbClient `swift test` hangs (15-90 min, orphaned swiftpm-testing-helper processes) · `FakeServer`'s pump Task captured self strongly (retain cycle), so every scripted-server test leaked a task polling every 2 ms (found with `sample` on three hung helpers) · weak capture; also deadlines in the demo harnesses (DemoDaemon, ShellDemoDaemon). The 15-min SWIFT_TEST_TIMEOUT stays as a backstop.
- golangci-lint refused "parallel golangci-lint is running" when two worktrees linted at once · its global lock · `--allow-parallel-runners` (2026-11-25).
- Two `make test` in one tree at once give xcodebuild "database is locked" · shared DerivedData · run one at a time per tree.
- Spec colour values to update (lead, with PO approval when folding into APP_DESIGN §5.4/§5.11): three spec pairs missed the spec's own 4.5:1 target, so m6b-02 nudged them (dark label.tertiary 8E8E96 -> 909098; Increase Contrast-only syntax.keyword light A8389F and syntax.comment dark 8B98A4); see decisions/m6b-02-contrast-hex-adjustments.md.
- Xcode is 26.6, not 27 · PO allowed it · every `#available(… 27)` branch must be re-checked after the upgrade; none exist yet.
- git is 2.40.1 (< 2.45 recommended) · `GIT_NO_LAZY_FETCH` behaviour must be probed · M2 records V31.
- `swift build` does not compile `.xcstrings`; plurals are tested in xcodebuild (decision m0-xcstrings-in-swiftpm).
- The spec's `CODE_SIGN_ENTITLEMENTS` command-line override is not used (decision m0-makefile-no-global-entitlements).
- SwiftPM prints no warnings for unused dependencies now because they are declared only when used (decision m0-dependency-versions).

## Waiting on a human
- **M7a by-hand pass (PO, ~10 min):** `make try-app`, then click each sidebar row, press ⌘1-⌘9, switch repository and scope (Scope pill), open the menu bar extra, toggle watching, and say what looked wrong. Known: menu items that need the repository/scope/triage focus stay disabled (m7a-12 Needs); the Today content arrives with M7a2.
- Xcode 27 install (before the App Store upload, M12/M13).
- Signing: create `clients/apple/Config/Signing.local.xcconfig` with `DEVELOPMENT_TEAM` for Away Access, Release and device builds.
- UI-test automation mode (V46): `sudo automationmodetool enable-automationmode-without-authentication`, once, before the first `make ui`.
- Screen Recording permission for the terminal (granted 2026-11-13, takes effect after a terminal restart): needed for `screencapture` of the Mac app. XCUITest-based goldens (M6+) do not need it.
- V58 second half: a Developer ID Application identity (only Apple Development exists here) and Sparkle (M13), to test whether the plumbd LaunchAgent survives a Sparkle update and relaunch. If it does not, a product choice: (a) the old app calls `unregister()` in Sparkle's will-relaunch hook, (b) the app runs plumbd itself for that session (V58 fallback), (c) accept CLI/MCP/hooks down until the next app launch. (handoffs/m0b-08.md)
- V57 idle re-measure of the Go hook p95 (needs a quiet machine: no swarm running).
- M2 floor-hardware performance numbers (this Mac is an M1 Max).
- Golden-screenshot approvals (`make approve-golden`, humans only), nightly on-device evals, real-device AWDL and camera pairing, notarization and App Store credentials: none due yet.

## Questions for the PO
- none yet (spec §18.2 #9-#11 remain open and non-blocking).

## Measured budgets (metric · budget · measured · hardware · date)
- entropy `small` cold generation · <= 5 s · 3.49 s · M1 Max (idle) · 2026-11-13
- plumb-hook PostToolUse p95 · < 30 ms · 7.3 ms · M1 Max · 2026-11-13
- plumb-hook SessionStart p95 · < 50 ms · 6.8 ms · M1 Max · 2026-11-13 (Swift hook; retired in M0c since V57 holds)
- Go plumb-hook cold p95 · < 30 ms (SessionStart < 50 ms) · 10.4-14.0 ms · M1 Max, load 16-39 (idle re-measure pending) · 2026-11-24
- Go plumb-hook PreToolUse, daemon up, p95 · < 30 ms · 13.2 ms · M1 Max, loaded · 2026-11-24; binary 6.5 MB
- FSEvents first event · — · about 11 ms; batches about 100 ms apart (0.1 s latency) · M1 Max · 2026-11-24
- SQLite (modernc.org/sqlite v1.63.0) · — · ledger insert < 0.1 ms, FTS query < 5 ms, WAL 4 readers + 1 writer mix 5 ms · M1 Max · 2026-11-24 (V52 "within 2x of GRDB" unchecked: no baseline)

## Measured tokens
- M0c: 6 agents, 0.44 M subagent tokens, 89 min (Haiku move + Sonnet retire).
- M0b: est $65.1 workflow agents (29; build $48.3, review $12.2, finish $3.6, verify $0.9); top m0b-06 $12.6, m0b-05 $12.6. No runaway agents.
- M1: est $33.8 workflow agents (22), m1-01 $11.1; lead session not included. Planner $2.7.

Note: the question watcher and the M2 runner args are also kept at ~/plumb-scratch/watch-asks.sh and ~/plumb-scratch/m2-args.json (the /tmp scratchpad may be cleaned). The runner args can be rebuilt from design/plans/M2-plan.md plus states for landed tasks.
