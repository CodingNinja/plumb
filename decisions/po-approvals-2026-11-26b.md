# PO approvals, 2026-11-26 (second batch): v1 scope decisions (lead-44)

**Date:** 2026-11-26, about 02:10 AEDT.
**In reply to:** `design/plans/V1-SCOPE-AUDIT.md` section 3 (lists A and B).
**The PO's words:** "Yes but on device ai add in some good stuff (use mac ai). Don't bother with iphone app at all
till later. Yes to the rest. 10, yes".

The task (lead-44) edited the spec for exactly these decisions. Deferred items keep their design text, marked "deferred
to v1.1", "after funding" or "after v1.0", and keep their seams. Section names below are `design/APP_DESIGN.md` unless
another file is named.

## List A (approved as worded)

| # | Decision | Spec sections changed |
|---|---|---|
| A2 | L2 determinism means the same findings (ids, states, severities, evidence); L1 stays byte-identical | cover note, P1 (§1), Build Order table (M4 row), §10.0 invariant, §14 quality bars, §15.3 #1, §16 M4 row, D-V1SCOPE; BUILD_PROMPT M4 |
| A4 | `plumb auth` moves from M8 to M14 | §3.2 (Local HTTP API row), §12.5 CLI table, §16 M8 row; BUILD_PROMPT M8; AM1 §9 M8 row |
| A6 | Health metrics move from M5 to M13 #6 (Quality Report) | §3.2 (Quality Report row), §16 M5 row, §16 M13 row; BUILD_PROMPT M5 |
| A8 | Snapshot appearances: all four only on the six golden screens; every other state in light and dark | §5.12 contrast row, §15.1 snapshot bullet, §16 M7b and M7c rows; BUILD_PROMPT M7b and M7c |
| A9 | No RTL run in v1 (English only); pseudo-localisation stays | §5.12 localisation row, §8.10 CI bullet, D-L10N, §16 M12 row; BUILD_PROMPT M12 |
| A10 | AM1 M12: keep the cross-compile gate, defer running core tests on Linux and Windows | AM1 §4.4 last bullet and §9 M12 row |
| A7 | M9 scheduler runs AI on power and when idle, no budgets; on-device evals once per release by a human | §3.2 (Intelligence rows), §11.5, §11.12, §8.9 `make eval-device` row, §16 M9 row; BUILD_PROMPT M9 and the human-gates list |
| A1, A3, A5, A11, A12 | Reviews, m4-05 real SQLite, no as-of work, merged tasks, new-plan ratio | already in `design/plans/PLANNING-BRIEF.md` "v1 lean rules"; no spec text needed |

## List B

1. **B1, iPhone deferred entirely** (stronger than the audit). The companion (M10), Away Access (M11) and any iPhone
   preview are deferred to after v1.0 ("later"). The protocol, transport and ledger seams stay. iOS stops being part
   of routine gates: the existing iOS code keeps one cheap compile check in milestone acceptance, and no new iOS work
   is planned. Sections: cover note, Build Order table (M10, M11, M12 rows), §3.2 (Companion heading note, Handoff
   row), §3.3 (new cut row), §6 and §7 and §7.4 (deferral notes), §16 intro and M10, M11 and M12 rows, D-V1SCOPE;
   AM1 §9 (M10, M11 rows, new "iOS in gates" paragraph) and §11 answer 3; BUILD_PROMPT §1, §6 (funding-demo path and
   iOS-gates bullets), M10, M11, M12, §11 Definition of Done; PLANNING-BRIEF lean rules 13-14.
2. **B2, richer on-device AI** (Apple Foundation Models, on-device, 0 bytes sent, optional, everything works with AI
   off, output labelled hypothesis). v1 M9 = Router + Foundation Models provider + validator, plus (1) doc summaries,
   (2) change explanations, (3) Ask cited prose including `explainArea`, (4) the Today briefing narrative paragraph,
   (5) duplicate and contradiction adjudication with shown reasoning, (6) drafted fix prompts. Deferred to v1.1: topic
   grouping and low-confidence intent classification. Sections: §3.2 (Intelligence rows, Intent row, Briefing row, Ask
   row), §4.5.18 Questions gallery note, §11.4 (task table with a new `fix.prompt.draft` row, the v1 task set
   paragraph, tier comment), §11.5, §16 M9 row, Build Order M9 row; BUILD_PROMPT M9.
   *Reading note:* the open-ended contradiction sweep and claim judgement stay M13 #7 (v1.1); the Ask box with hybrid
   search stays M13 #4 (after funding). v1 M9 ships the cited-prose synthesis behind `explainArea` and the briefing.
3. **B3, MCP:** 13 core tools plus `get_agent_instructions`, `check_freshness` and `get_history`; the other extended
   tools (`find_implementation`, `list_ideas`, `register_idea`, `knowledge_query`, `verify`) are v1.1. Sections: §3.2
   (MCP row), §12.2.3 note, §16 M8 row; BUILD_PROMPT M8.
4. **B4, hooks:** SubagentStart/Stop and the PreToolUse duplicate guard move to v1.1; `before_create_doc` stays.
   Sections: §3.2 (hooks and PreToolUse rows), §12.7, §16 M8 row (acceptance now checks `before_create_doc`);
   BUILD_PROMPT M8.
5. **B5, M13:** #1 Refusal Report is pulled into the v1 demo path (after M8 core); #8 impact simulation in v1.0 if
   green; #2, #3, #4, #6, #9 after funding; the rest v1.1, including Alignment. Sections: §3.4 intro, §16 M13 row,
   Build Order M13 row; BUILD_PROMPT M13.
6. **B6, decay statistics (m5-24):** deferred to v1.1. Sections: §3.2 (decay row, now Could v1.1), §3.3, §16 M5 row;
   BUILD_PROMPT M5.
7. **B7, notarisation:** not needed for the demo. A thin signed and notarised DMG with Sparkle is required before
   inviting early users; V58 stays open. Sections: §8.7 Mac bullet, §16 M12 row; BUILD_PROMPT M12.
8. **B8, Linux and Windows `plumbd` installers:** v2; the seams stay. Sections: §3.3 (new row), §16 M12 row; AM1 §9
   M12 row.
9. **B9, localisation:** unchanged (English only, strings in catalogues). No spec change beyond A9.
10. **B10, small UI trims:** Decisions per branch show the default branch plus a badge (§4.5.6, §16 M7b); Settings drops
    the activity-retention control and the entitlement pane (§4.5.21 Privacy and Companion rows, §16 M7c; BUILD_PROMPT
    M7c); the in-app Index Inspector is deferred (§3.3, §4.5.21 Advanced, §4.2 Index Inspector row, §16 M12); the Homebrew
    cask for the app is deferred and the `plumb-cli` formula stays with M13 #3 (§8.7, §8.1 A1, §16 M12).
11. **B11, accuracy thresholds:** precision ≥ 0.95 stays a hard gate. Recall for non-integrity rules stays ≥ 0.90, but
    0.80-0.90 is a warning, not a failure. Sections: §11.12 ship-gate row, §15.4 sentence, §16 M4 and M5
    rows; BUILD_PROMPT M4 and M5.

## Also added

- §16 "v1 funding-demo path": the audit's section 5 build order, with M9 added after M8 core because the iPhone
  preview is dropped: M4 → M5 (+MP) → M7b → M7c → M8 core → M9 → M13 #1 → demo hardening. Mirrored in BUILD_PROMPT §6.
- §3.3 explicit cuts: new rows for the companion, Linux/Windows installers, deferred MCP tools and hooks, deferred AI
  tasks and decay statistics, and the UI trims.
- §17 decision log: row D-V1SCOPE.
- PLANNING-BRIEF "v1 lean rules" 13 (no new iOS work, iOS out of per-task gates) and 14 (this batch).
- V1-SCOPE-AUDIT: a "PO decisions 2026-11-26" header block.

## Not done here (needs a separate task)

- Make targets, CI and the land gate: nothing was changed. If `make test` or milestone acceptance still builds or tests
  iOS, a wiring task should drop it and add the one compile check (Makefile and CI are hot files, outside this scope).
- Plan files for M4, M5 and later milestones were not edited (m5-24 decay statistics, m5-29 health metrics, M8
  `plumb auth` and the extra MCP tools and hooks should be removed from their plans by the lead).

## Follow-up (PO, 2026-11-26 ~02:35 AEDT): "Ask anything" stays in v1

The PO's words: "ask anything needs to stay. make a quick note, you can write it up better when we restart."
So the open Ask box (free-form questions, hybrid search plus on-device cited prose; APP_DESIGN §4.5.18, §11.9, §11.10)
is **v1, not after funding**. lead-44 had read it as staying M13 #4. **To do (next lead session):** move Ask and hybrid
search into the v1 path (with M9), and update §3.4, the §16 M9/M13 rows, the BUILD_PROMPT M9/M13 sections and the funding-demo
path note.
