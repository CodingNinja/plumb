# lead-33: timing checks only warn (PO rule, 2026-11-25)

**Rule (PO, verbatim).** "make all timing tests just warnings that we mark, we can come back later once the whole app
is built and fix any performance issues if they really exist... It's important we don't waste time chasing 'slow' code
that's really just our laptop doing a huge amount of work concurrently."

**What changed.** Any assertion about HOW LONG something takes never fails, in land gates or in milestone acceptance.
It prints `PERF-WARN <metric>: <measured> (budget <n>, load <1-min load avg>)`, appends one JSON line
`{metric, measured, budget, unit, load, test, time}` to `.build/perf-warnings.jsonl` at the repo/worktree root, and
passes. There is no strict mode: `PLUMB_PERF_STRICT` and `PLUMB_STRICT_TIMING` are gone.

**What stays hard.** Correctness deadlines: a wait for something that must happen (20-30 s, returning early), hang
guards, `.timeLimit`, and the correctness half of mixed checks (for example "the shell is cut off after the 3 s timeout,
not before" and "git is not killed before the grace period" stay failures; only "and not much later" warns). Tests on a
fake clock (testing/synctest, ManualClock) assert exact virtual durations and are deterministic: not timing checks, unchanged.

**Helpers.**
- Go: `backend/internal/testsupport/perfwarn` (`Check(t, metric, measured, budget)`, `Within(t, metric, measured, lo, hi)`,
  `CheckValue`). Repo root = nearest parent with `.git` (file or directory), so worktrees work.
- Swift: `PerfWarn.check(...)` in `PlumbSnapshotSupport` (imported by PlumbKit and PlumbShell tests; the PlumbClient test
  target does not import it and has no timing assertion).
- Measuring the ledger: `cat .build/perf-warnings.jsonl`. M12 runs the one perf pass, on a quiet machine, over it.

## Spec delta for PO approval

Acceptance gates that were timing budgets (BUILD_PROMPT §6 M6 check 1 "5k-line first paint <= 150 ms"; M5
check_prior_decisions < 300 ms; M7a2 "5 items triaged by keyboard in < 1 min"; the M0b hook p95; the M2 storm timings)
become recorded PERF-WARNs until the M12 perf pass. The budget numbers are unchanged. This supersedes
`decisions/m6b-05-first-paint-budget-warning.md` (strict mode under `quiet run` in M6b acceptance) and the phase-4
perf addendum of `design/plans/PLANNING-BRIEF.md` (replaced). APP_DESIGN.md and design/amendments/ are untouched; if the
PO wants the spec text to say "recorded warning until M12", that edit is the PO's.

Left for other owners (outside this task's scope): `tools/agents/quiet` and its README/lessons mentions (rule 9 still says
"timing budgets only WARN in gates"), the Makefile `perf-m5` text, and `design/plans/M1.workflow.js`. `quiet run` is no longer
needed for acceptance.

## Converted tests

| File:line | Metric | Budget | Kept hard |
| --- | --- | --- | --- |
| backend/tests/integration/m2_test.go:175 | m2.storm-touch-10000-files | 10 s | the 20 s wait for the storm job, exactly 1 storm job, <= 50 jobs |
| backend/internal/watch/fsevents_darwin_test.go:85 | fsevents.create-delivery | 2 s | the event arrives (waitFor deadline) |
| backend/internal/watch/fsevents_darwin_test.go:252 | fsevents.batch-gap (was strict-only, PLUMB_STRICT_TIMING) | 70 ms..1 s | all 10 files seen, batching happens |
| backend/internal/watch/fsevents_darwin_test.go:256 | fsevents.mean-batch-spacing | latency/2..2 s | same |
| backend/internal/hook/hook_test.go:287 | hook.request-over-socket-deadline | 1 s | the call errors on the 50 ms context deadline |
| backend/internal/git/runner/fake_test.go:201 | runner.timeout-and-cancel | 5 s | ErrTimedOut and context.Canceled results, no leaked slots |
| backend/internal/git/runner/fake_test.go:272 | runner.kill-after-cancel | KillAfter + 1.5 s | not killed before KillAfter - 100 ms |
| backend/internal/git/discovery/discover_test.go:150 | discovery.shell-cut-off | 4.5 s | not cut before 2.9 s |
| backend/internal/git/discovery/discover_test.go:151 | discovery.discover-total | 5 s | fallthrough git is chosen |
| clients/apple/packages/PlumbKit/Tests/PlumbRenderTests/TextKit/FirstPaintTests.swift:41 | first-paint.work-median | 150 ms | page is partial, viewport laid out, block counts |
| clients/apple/packages/PlumbKit/Tests/PlumbRenderTests/TextKit/FirstPaintTests.swift:42 | first-paint.wall-median | 150 ms | same (the test is renamed longDocFirstPaintBudgetIsRecorded; PLUMB_PERF_STRICT removed) |

Reviewed and left alone (not timing checks): synctest tests with exact virtual durations (watch batcher/planner, session,
demo host, store lane, conformance transcripts `at_ms`), `time.Since` values that are only logged (invariant7, m2 cold
ingest, RenderServiceTests build time, DemoReaderTests first-page decode), the Go benchmarks (no thresholds),
`.timeLimit(.minutes(5))` suites, the 30 s `eventually`/`waitUntil` deadlines, TriageDemoTests `elapsedSeconds == 24`
(a manual clock), and the two UI launch tests in `clients/apple/uitests` (no timing). The unlanded UI tests of m7a2-06
("5 items triaged by keyboard < 1 min", `testTriageFiveByKeyboard`) are not on master: the plan card now says "time recorded
as PERF-WARN against the 1 min budget"; that task converts its own assertion with `PerfWarn.check`.

**Plans reworded** (budget numbers kept): M0b, M1, M2-go, M4, M5, M6a, M6b, M7a, M7a2 `.json`; M4 and M5 now point at
`testsupport/perfwarn` instead of the not-yet-built `testsupport/budget`, and M5's `perf-m5` acceptance run no longer needs
`quiet run`. `milestone.workflow.js` PREAMBLE has the rule; PLANNING-BRIEF.md's phase-4 perf addendum is replaced.
