# V1 scope audit: what to keep, simplify, defer or cut (lead-39, 2026-11-26)

> ## PO decisions 2026-11-26 (about 02:10 AEDT, reply to section 3)
>
> The PO's words: "Yes but on device ai add in some good stuff (use mac ai). Don't bother with iphone app at all till
> later. Yes to the rest. 10, yes". Full record: `decisions/po-approvals-2026-11-26b.md`. The tables below are the
> audit as written; where they differ, this block wins.
>
> - **List A (1-12): approved** as worded.
> - **B1: stronger than recommended.** The iPhone app is deferred entirely to after v1.0 ("later"): M10, M11 and any
>   iPhone preview. The seams stay. iOS leaves routine gates; one cheap compile check of the existing iOS code stays.
> - **B2: richer on-device AI than "thin".** v1 M9 = Router + Foundation Models provider + validator, plus doc
>   summaries, change explanations, Ask cited prose (incl. `explainArea`), the Today briefing narrative, duplicate and
>   contradiction adjudication with shown reasoning, and drafted fix prompts. Topic grouping and low-confidence intent
>   classification: v1.1.
> - **B3-B11: approved** as recommended (MCP 13 + 3 tools; SubagentStart/Stop hooks and PreToolUse guard to v1.1;
>   M13 #1 in the demo path, #8 if green, #2 #3 #4 #6 #9 after funding, the rest v1.1; decay statistics to v1.1;
>   thin notarised DMG with Sparkle before early users, V58 open; Linux/Windows installers v2; localisation unchanged;
>   the four small UI trims; precision hard, recall 0.80-0.90 warns).
> - **Build order (section 5, with M9 added because the iPhone preview is dropped):** M4 → M5 (+MP) → M7b → M7c →
>   M8 core → M9 → M13 #1 → demo hardening.

**For:** the PO. **Principle (PO, 2026-11-26):** "we can 'over engineer' in v2, this is our v1 app to get another
round of funding remember, there is more coming later." v1 must be shippable, trustworthy and impressive in a demo and
to early users. Cheap seams stay (`design/architecture-seams.md`), so v2 is an upgrade, not a rewrite.

**Calls:** **Keep** (needed for a trustworthy, demonstrable v1) · **Simplify** (keep the feature, cut the ceremony) ·
**Defer** (v1.1/v2, with the seam that keeps it cheap) · **Cut** (no clear user value).
**Numbers:** M4 and M5 counts come from their plan files. Every later milestone has no plan yet, so its task count is
an estimate from its deliverable list (marked ≈). Cost guide: M1 cost about $3.40 per landed task (build, review and
finish); on 2026-11-25 the swarm landed 170 tasks across four parallel tracks.

---

## 1. Verdict

1. **M4 and M5 are less over-engineered than they look.** M4 has 34 tasks: 15 are framework (engine contract, runner,
   four stores, test harness, purity lint, pipeline wiring, eval harness, dump), 3 are checks and acceptance, and 16
   are engines that make findings. That is about 1.1 framework tasks per feature task. M5 then reuses the framework:
   11 framework or check tasks against 26 feature tasks (0.4 to 1). The framework is a one-off cost, and most of it
   is what makes findings repeatable and evidence-backed. Only 2 M4 tasks have landed (m4-01, m4-04), and the next
   five are underway or ready, so the framework can't be cut now, only trimmed.
2. **The ceremony in M4 and M5 is in reviews and in byte-for-byte checks.** M4 sends 14 of its 34 tasks to a
   reviewer. Lessons rule 7 says to review only where reviews have found bugs. M4 and M5 also still plan
   byte-identical L2 dumps (L2 = the findings layer), which you have already approved replacing with a "same
   findings" check. Trimming both saves about **8-10 task-equivalents** and a few hours on the longest chain of
   dependent tasks.
3. **The real over-engineering risk comes after M8.** M11 Away Access is about 22 tasks: signed commands from the
   phone's secure chip, end-to-end encryption, opaque record names, padded payloads. An investor demo doesn't need
   it. The rest:
   - M10 Companion: about 32 tasks.
   - The Linux and Windows previews AM1 adds to M12.
   - `plumb auth` tokens in M8, which only the v1.1 HTTP API uses.
   - 8 extra MCP tools.
   - The full M9 AI scheduler and its 5 AI tasks.
   - 14 Should items in M13: about 45 tasks.
4. **The biggest risk is a gap, not too much engineering.** Milestone **MP** (AM1 §9: `plumbd` serving real engine
   results to the apps) has no plan and no §16 acceptance row. Today `plumbd` runs only in demo mode, so the Mac app
   shows the demo world, not your repositories. Without MP there is no demo on a real repo.
5. **Size.** Full v1 as specified is about 310 tasks: 32 left in M4, 37 in M5, about 241 unplanned. The funding-demo
   path in section 5 is about 160 tasks, roughly half, and it keeps every trust promise.

## 2. Per-milestone tables

### M4 Deterministic engines I (32 of 34 tasks left; m4-02 ready, m4-03 and m4-05 in progress)

| Item | What it is | Call | Saving | Risk if cut | Spec |
|---|---|---|---|---|---|
| m4-02, 03, 06, 13 | engine contract, ordering check, runner, wiring into indexing | **Keep** | — | nothing else can run | §8.6, §10.0 |
| Incremental runs (dirty set, m4-06) | re-derive only what changed | **Keep** | — | adding it to 35 engines later costs more than now | §10 intro, §15.3 #7 |
| m4-08..m4-11 stores | 4 database stores with contract tests | **Simplify:** review only m4-10 (enforces "no finding without evidence") | 3 reviews ≈ 1.5 tasks | low: contract tests and gates still run | AM1 §4.5 |
| m4-05 test harness | shared harness for engine tests | **Simplify:** use real temporary SQLite, no in-memory fake stores (unless already written) | ≈ 0.5 task | none; fakes can drift from the real stores | — |
| m4-07 purity lint | stops engines reading the clock or the ledger | **Simplify:** keep the lint bans, drop the review | 1 review | none: the lint already exists from M0b | P1, §15.3 #1 |
| m4-14 eval harness | measures how accurate findings are against the fixture | **Keep** (with review) | — | bad findings would ship | §15.4 |
| m4-15..m4-30 engines | links, duplicates, intent, freshness, authority, findings, attention… | **Keep** (only m4-28 reviewed) | — | these are the product | §10.5–§10.7, §10.12 |
| m4-31 dump and m4-33 invariant #1 | proves rebuilds give identical results | **Simplify:** L1 byte-identical; L2 = same findings (ids, states, severities, evidence); no review on m4-31 | ≈ 1 task + 1 review | none: you approved this | §10.0, §15.3 #1, §16 M4 |
| `AsOf` date filter (already in m4-04) | ledger "as of a date" | **Leave** as built; no new callers before v1.1 | — | — | §10.0 last line |

### M5 Deterministic engines II (37 tasks, not started)

| Item | What it is | Call | Saving | Risk if cut | Spec |
|---|---|---|---|---|---|
| m5-02..m5-05 stores | claims, directives, decisions, views | **Simplify:** review only m5-02 (claims) | 3 reviews ≈ 1.5 tasks | low | AM1 §4.5 |
| m5-06..09, 11 claims, evidence, refutations | "is this still true", Known non-facts | **Keep** | — | core promise | §10.9, §10.19 |
| m5-10 refusal basis and premise | engine behind "Why did it say no?" | **Keep** (the demo uses it) | — | no Refusal Report | §10.18 |
| m5-12..15 directives, instruction rules, command checks, prompt-injection flags | Agent Context and agent safety | **Keep** | — | agents read these docs | §10.8, §10.17 |
| m5-16..22 systems, decisions, ideas, tripwires, prior check, impact, quality gate | the "we rejected Redis" story | **Keep** | — | demo centrepiece | §10.10, §10.11 |
| m5-23, 25 change reports, branch divergence | Timeline, agent branches | **Keep** | — | — | §10.13 |
| m5-24 decay statistics | ranking signal + one "Why?" sentence | **Defer** (B6) | 1 task | one sentence less; ranking uses 1.0 | §10.11, §3.2 row |
| m5-26..28 sanitiser, capsules, briefing | agent context, first-run aha | **Keep** | — | — | §10.16 |
| m5-29 health metrics | numbers for the Quality Report (a Should) | **Defer** into M13 #6 (A6) | 1 task | none for Must features | §10.15, §16 M5 |
| m5-32 attention budget, quiet start | calm Today | **Keep** | — | Today floods | §4.5.3, §10.12 |
| m5-33 dump | as m4-31 | **Simplify** like m4-31, no review | ≈ 0.5 task | none | §15.3 #1 |
| m5-34 eval suites + m5-35 fixture checks | accuracy checks | **Simplify:** merge m5-34 into m5-35 | 1 task | none | §16 M5 |

### MP Daemon serving real data (AM1 §9; no plan yet, ≈ 22 tasks): **Keep, plan now**

| Item | What it is | Call | Saving | Risk if cut | Spec |
|---|---|---|---|---|---|
| Real-mode `plumbd` | the ops the Mac screens use, answered from the real stores; live updates from the change feed; LaunchAgent | **Keep, start ops for M2/M3 data next to M4/M5** | adds work; saves calendar time | no real-repo demo | AM1 §3, §5, §9 |
| Identity interfaces with the hard-coded account | seams for teams later | **Keep** (built at M0b) | — | — | AM1 §6 |
| Streams and back-pressure for every op | — | **Simplify:** only the ops screens use in v1 | ≈ 3 tasks | none | AM1 §5.5 |

### M7b Knowledge screens (≈ 18)

| Item | What it is | Call | Saving | Risk if cut | Spec |
|---|---|---|---|---|---|
| Documents, Findings + Safe to archive, Systems + System page, Decisions, Ideas | the knowledge screens | **Keep** | — | engines invisible | §4.5.4–§4.5.8, §4.5.15–16 |
| Decisions per branch | each branch's version of a decision | **Simplify:** default branch, plus a "differs on branch X" badge (B10) | ≈ 1-2 tasks | rare case | §4.5.6 |
| State-matrix snapshots in 4 appearances | every empty/loading/error state × light, dark, Increase Contrast, Reduce Transparency | **Simplify:** light + dark everywhere; all 4 only on the six golden screens (A8) | ≈ 2 tasks (also M7c) | a contrast slip on a minor screen | §5.12, §16 M7b/M7c |

### M7c Activity, Agent Context, search, settings, onboarding (≈ 28)

| Item | What it is | Call | Saving | Risk if cut | Spec |
|---|---|---|---|---|---|
| First run, Briefing (deterministic), aha card | the demo opener | **Keep** | — | weak first minute | §4.5.1–§4.5.2 |
| Timeline, Change Report, view at commit, Not-in-main | history | **Keep** | — | — | §4.5.12, §4.5.14 |
| Agents (receipts), Agent Context | "what the agent said vs git" | **Keep** | — | demo beat | §4.5.10, §4.5.13 |
| Palette + exact search across repos | ⌘K | **Keep** | — | — | §4.5.18 |
| Repository page | Briefing + Integrations tabs | **Keep** (the Quality tab comes with M13 #6) | — | — | §4.5.23 |
| Every Settings pane | — | **Simplify:** General, Repositories, Agents (connect/remove), Privacy (Router, 0 bytes sent), ledger export/import. Activity retention and the entitlement self-check stay as defaults plus a diagnostics line (B10) | ≈ 3 tasks | fewer knobs | §4.5.21 |

### M8 CLI, MCP, hooks (≈ 32)

| Item | What it is | Call | Saving | Risk if cut | Spec |
|---|---|---|---|---|---|
| `plumb` CLI, `plumb-hook`, install, `doctor`, `integrations`, `ledger export/import` | the agent door; no data loss | **Keep** | — | — | §12.5, §8.3 |
| 13 core MCP tools, repo resolution, trust notice, refuted flags | what agents call | **Keep** | — | demo centrepiece | §12.2.1–§12.2.2 |
| 8 extended MCP tools | history, freshness, implementation, ideas, register idea, query, instructions, verify | **Simplify:** ship `get_agent_instructions`, `check_freshness`, `get_history`; defer 5 (B3) | ≈ 5 tasks | power users miss 5 tools | §12.2.3 |
| Hooks: SessionStart, PostToolUse, Stop nudge, SessionEnd | briefing, attribution, read tracking | **Keep** | — | no receipts | §12.7 |
| SubagentStart/Stop, PreToolUse duplicate guard (off by default) | — | **Defer** (B4); `before_create_doc` covers duplicates | ≈ 3 tasks | guard was opt-in anyway | §12.7, §18.2 #5 |
| Proposal review (Apply/Copy/Reject/Defer) | the only user-approved repo write | **Keep**: Apply needs a user-intent token, refuses a changed base, has Undo | — | — | §12.6, §15.3 #4 |
| `plumb auth` bearer tokens and minting rules | tokens for the v1.1 HTTP API | **Defer to M14** (A4) | ≈ 2 tasks | none in v1 | §12.5 CLI table, §16 M8 |
| Spool for app-closed hook events; Cursor/Codex snippets | — | **Keep** (cheap, no data loss) | — | — | §12.10 |

### M9 On-device intelligence (≈ 22)

| Item | What it is | Call | Saving | Risk if cut | Spec |
|---|---|---|---|---|---|
| Router, on-device-only rule, route record, Router activity "0 bytes" | one privacy gate; hosted AI drops in later | **Keep** | — | privacy story | §11, AM1 S44 |
| Apple model provider, Null/Replay, validator, cache, hedge quoting | AI that never asserts | **Keep** | — | trust | §11.1–§11.6 |
| Summaries, change explanation | the visible AI | **Keep** | — | — | §11.4 |
| Low-confidence intent, topics, duplicate adjudication | AI refinements of deterministic results | **Defer** (B2) | ≈ 5 tasks | slightly rougher labels | §11.4, §3.2 Intelligence |
| Scheduler (thermal, power, idle, budgets) | when AI runs | **Simplify:** only on power and when idle; no budgets (A7) | ≈ 1-2 tasks | none | §11.5 |
| Nightly on-device evals | — | **Simplify:** once before each release, by a human (A7) | — | — | §11.12 |

### M10 Companion over LAN (≈ 32) and M11 Away Access (≈ 22)

| Item | What it is | Call | Saving | Risk if cut | Spec |
|---|---|---|---|---|---|
| M10 iPhone/iPad reader, pairing, mTLS, sync, 5 commands | the phone app | **Defer to after funding** (B1) | ≈ 32 | "no iPhone app" at the pitch; a simulator preview on demo data fills it | §6, §7.1–§7.3, §3.2 Companion |
| M11 Away Access | encrypted iCloud mirror, signed commands | **Defer to v1.1** (B1) | ≈ 22 | phone works only on the same Wi-Fi (or not at all, if M10 is deferred too) | §7.4, §15.3 #14 |

### M12 Release (≈ 20)

| Item | What it is | Call | Saving | Risk if cut | Spec |
|---|---|---|---|---|---|
| Performance pass | — | **Keep**, but only the budgets people feel: first paint, search, triage, hook, first-run aha | ≈ 2 tasks | — | §14 |
| App icon, motion, copy review, privacy pane + egress log, diagnostic bundle | — | **Keep** | — | demo polish, trust, support | §5.10, §13.1 |
| Notarisation, Sparkle, profile-expiry check | install and update outside the App Store | **Keep; do a thin version before early users** (B7) | — | Gatekeeper blocks unsigned apps | §8.7 |
| Index Inspector (in-app), Homebrew cask | — | **Defer** (B10) | ≈ 2 tasks | the CLI dump and the DMG cover them | §16 M12 |
| Right-to-left test run | — | **Defer** (A9): v1 ships English only | ≈ 0.5 | none | §8.10 |
| Linux/Windows core tests and `plumbd` installers | AM1 developer previews | **Defer** the test runs (A10) and the installers (B8); keep the cross-compile gate | ≈ 3 tasks | — | AM1 §9 M12 |
| Six goldens approved by a human | — | **Keep** | — | — | §16 M12 |

### M13 Ship-if-green (≈ 45) and M14

| Item | Call | Spec |
|---|---|---|
| #1 Refusal Report | **Pull forward into the demo** (B5) | §4.5.11 |
| #8 single-node impact simulation | **Keep for v1.0 if green** (small; the engine is in m5-21) | §3.4 |
| #2 Session review, #3 `plumb check` + CI tarball, #4 hybrid search + Ask, #6 Quality Report, #9 `explain_constraint` | **After funding**, in this order (B5) | §3.4 |
| #5 Learn lens, #7 claim judgement, #10 widgets, #11 Spotlight/App Intents, #12 annotations, #13 Alignment, #14 the rest | **v1.1** (B5); their data and seams already exist | §3.4 |
| M14 HTTP Knowledge API | **Confirmed v1.1**: spec line 54, §3.3, §16 M14 ("starts only after the v1.0 Definition of Done"), BUILD_PROMPT §6 M14. `plumb auth` moves here (A4) | §12.3 |

## 3. Decision lists

### (A) Apply now under your approved principle (no user-visible v1 change)

1. **Reviews:** M4 keeps `review` only on m4-03, m4-06, m4-10, m4-13, m4-14 and m4-28. Remove it from m4-07, m4-08,
   m4-09, m4-11 and m4-31. M5 keeps it only on m5-01 and m5-02. Remove it from m5-03, m5-04, m5-05 and m5-33.
2. **L2 = same findings:**
   - m4-31 and m5-33 dump L1 byte for byte, plus a findings summary for L2.
   - m4-33's invariant #1 compares L2 as the same findings (ids, states, severities, evidence).
   - Reword §10.0, §15.3 #1, §16 M4 and BUILD_PROMPT M4 to match.
3. **m4-05:** use real temporary SQLite stores, not in-memory fakes, unless they're already written.
4. **`plumb auth` moves from M8 to M14.** Keep invariant #10 for MCP: no agent path can create a human judgment.
5. **No "as of a date" work before v1.1.** No new callers of `ledgerview.AsOf`. The day-boundary `as_of` stays.
6. **m5-29 health metrics** moves to M13 #6 (Quality Report). Remove it from M5's acceptance and §16 M5.
7. **M9 scheduler:** run AI only on power and when idle, with no budgets. On-device evals run once per release by a
   human, not nightly.
8. **Snapshot matrix:** every state in light and dark. All four appearances only on the six golden screens.
9. **Right-to-left test run:** defer, since v1 ships English only. The pseudo-localisation run stays.
10. **AM1 M12 row:** keep the cross-compile gate; defer running the core tests on Linux and Windows.
11. **Merge m5-34 into m5-35.** Fold m4-07 into m4-03 if m4-07 hasn't started.
12. **New-plan rule from M7b on:** keep the framework-to-feature task ratio at or below 0.5, and list framework tasks
    in each plan's notes.

### (B) Your call (removes or delays something users see, or changes a spec promise)

1. **Companion (M10) and Away Access (M11):** *Recommend:* defer both until after funding, then build them together.
   - A phone app that only works on the same Wi-Fi disappoints Jordan ("pointless if it requires the Mac on the same
     Wi-Fi", §3.2).
   - Away is the costliest security work in the spec.
   - For the pitch, show the iPhone reader in the simulator on demo data (≈ 3 tasks).
   - **Cheap later:** human-only truth is already in the ledger, and the protocol and transport seams exist.
   - **Costs more later:** if you ship LAN first, pairing must already exchange Away's keys, or users re-pair later.
2. **On-device AI scope (M9):** *Recommend:* a thin M9 after the demo core. Keep Router, provider, validator,
   summaries and change explanations. Defer low-confidence intent, topics and duplicate adjudication.
   - "Works fully with AI off, private AI on-device, 0 bytes sent" is a stronger pitch than more AI tasks.
3. **MCP breadth:** *Recommend:* the 13 core tools plus `get_agent_instructions`, `check_freshness` and
   `get_history`. Defer the other 5 extended tools. Adding tools later is cheap; changing a published tool is not.
4. **Hooks:** *Recommend:* defer the SubagentStart/Stop hooks and the PreToolUse duplicate guard (off by default
   anyway) to v1.1. `before_create_doc` covers duplicates in the demo.
5. **M13 selection:** *Recommend:*
   - Pull #1 Refusal Report into the demo: it's a signature moment, and its engine is m5-10.
   - Build #8 (impact simulation) for v1.0 if green.
   - Build #2, #3, #4, #6 and #9 after funding.
   - Make the rest v1.1, including Alignment, which is new and large.
6. **Decay statistics (m5-24):** *Recommend:* defer. It's a Must row, but it only adds one "Why?" sentence.
7. **Notarisation timing:** *Recommend:* not needed for a demo on your own Mac. Do a thin signed and notarised DMG
   with Sparkle **before inviting early users**. V58 is still open: does the `plumbd` LaunchAgent survive a Sparkle
   update? Finding that out late costs more. This needs your Developer ID.
8. **Linux and Windows `plumbd` installers (AM1 M12):** *Recommend:* defer to v2. No Mac user needs them, and the
   seams (cross-compile gate, three watcher backends) stay.
9. **Localisation breadth:** *Recommend:* no change. v1 is already English only, with every string in a catalogue,
   which keeps translation cheap later.
10. **Small UI trims:**
    - Decisions per branch: show the default branch plus a badge.
    - Settings: drop the activity-retention and entitlement panes.
    - Defer the in-app Index Inspector and the Homebrew cask.

    *Recommend:* yes to all four. None appears in the demo.
11. **Accuracy threshold:** *Recommend:* precision stays a hard gate (wrong findings destroy trust). Recall for
    non-integrity rules stays at ≥ 0.90 but becomes a warning between 0.80 and 0.90, so one shy rule can't block a
    milestone. This follows the spec's own P7 ("precision over recall"); it changes the M4 and M5 acceptance.

## 4. Gates: what stays hard in v1, what relaxes

**Hard gates in v1 (they protect user trust):**
- **No data loss:** #2 (the ledger survives a rebuild and history rewrites, 20 of 20 judgments); ledger export and
  import; spooled hook events ingested exactly once.
- **Never writing to repositories:** #3 (`.git` and the worktree unchanged); #4 (every write needs a user-intent
  token); #11 (no lazy fetch); Apply refuses a changed base and Undo restores.
- **Privacy:** #6 (no network with default settings); Router activity shows 0 bytes sent; planted secrets stored
  redacted.
- **Evidence and determinism:** #8 (no finding without evidence); #1 (L1 byte-identical, L2 the same findings); #7
  (incremental equals cold); #15 (engines form an acyclic graph); zero false High findings on the edge profile;
  integrity rules exact; precision ≥ 0.95.
- **Human-only truth:** #10 (agent writes are attested, never judged); #12 (suppressions hide only what they name);
  #17 (refutations stick); #13 if a companion ships.
- **Agent safety:** #16 (sanitised agent context); #9 (hedged claims never restated as certain); #5 (everything works
  with AI off).

**Relax (they stay as checks, but don't block the next milestone):** every timing budget is a warning until M12
(already done), and the M12 pass enforces only the budgets people feel · recall between 0.80 and 0.90 warns (B11) ·
snapshot appearances (A8) · on-device evals once per release (A7) · real-device AWDL and CloudKit dashboard checks
only if M10 or M11 ship · #14 (signed commands) moves with M11 · RTL run (A9).

## 5. The funding-demo path

**Build, in this order (≈ 160 tasks):** M4 with the trims (≈ 27) · M5 with the trims (≈ 33) · **MP**, alongside
M4 and M5 (≈ 20) · M7b (≈ 16) · M7c with the trims (≈ 24) · M8 core (≈ 24) · M13 #1 Refusal Report (≈ 4) · demo
hardening (≈ 10: app icon, copy review, a speed pass on the demo repos, a scripted demo repository, and the iPhone
simulator preview from B1).

**The demo, in seven beats, all on a real repository with AI off:**
1. Drag `~/code` into Plumb. Six repos appear, and the aha card arrives within 20 seconds.
2. Today shows a few findings, each with its evidence and basis. One key triages each one.
3. The System page names the Source of truth and the Known non-facts. Copy capsule.
4. The Reader shows margin pins, and Verify marks "changed since verified".
5. Claude Code asks Plumb's MCP tools "use Redis for rate limiting?" and gets back "ADR-0007 rejected it".
6. The agent proposes a doc fix. You review it in Today and Apply it. Nothing touches the repo without you.
7. "Why did it say no?": paste a refusal and see the premise it rested on.

**After funding:**
- v1.0 for early users: notarised DMG with Sparkle (B7), thin M9, the rest of M12, then M13 #8, #2, #3, #4, #6, #9.
- Then the companion: M10 and M11 together.
- Then v1.1: the M13 remainder, M14 HTTP API, Time Machine, deferred MCP tools and hooks, Linux/Windows previews.

**Where deferring would cost more later (so these stay in v1):** incremental engine runs · the pack catalogues and
open-string kinds (S51–S54) · string catalogues · the ledger's human/companion/agent split · proving the update path
early (V58) · exchanging Away keys at pairing, if a LAN companion ships first.
