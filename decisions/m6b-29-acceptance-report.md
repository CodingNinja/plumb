# m6b-29: M6b acceptance report (worktree m6b/29-acceptance rebased on master, PLUMB_REQUIRE_FIXTURES=1)

Context: acceptance run of every non-UI `acceptance[]` command of design/plans/M6b.json. First pass (fresh clone of master 721563ed,
load 80-344) found three problems; they are fixed in this branch (below) and the checks re-run. UI checks are deferred to the UI pass.

## Fixes made by this task
1. Makefile `test-apple-pkg`: the PlumbKit run now gets `PLUMB_DEMO_PLUMBD` / `PLUMB_DEMO_DATA`, so ReaderDemoIntegration runs instead of
   failing with `PLUMB_DEMO_PLUMBD is not set` when `PLUMB_REQUIRE_FIXTURES=1` (lead grant). Evidence: after the fix the suite
   "ReaderDemoIntegration passed" (5 tests) inside `make test-apple-pkg`.
2. Hang guards (PO-approved 2026-11-26): OffscreenWebRenderer's load/script/PDF waits are one named 60 s constant
   (`OffscreenWebRenderer.hangGuard`, commented as a hang guard, not a speed check). A step slower than 5 s prints
   `PERF-WARN offscreen web view, <step>: <s> (slow-step threshold 5 s, hang guard 60 s, load <n>)` and still succeeds. The Mermaid
   attachment `settle` wait and the ReaderSession "first page shown" wait use one shared 120 s constant (`hangDeadline`,
   Tests/PlumbRenderTests/Support/SessionTestSupport.swift). No timing assertions anywhere.
3. Plan typo: the acceptance grep in design/plans/M6b.json names `.build/logs/test-apple-pkg.log`; that file does not exist. The PlumbKit
   output is `.build/logs/test-apple-kit.log`, which is what this report greps. (Plan wording left unchanged, it is outside this task's scope; lead to correct.)

## Results (command: key output)
- `PLUMB_REQUIRE_FIXTURES=1 make test-apple-pkg` (run 1 on the branch, load ~100): FAILED on one test only,
  `demoDiagramIsOneVectorPage(variant: .light)` "making the PDF took too long": the PDF step exceeded even the new 60 s guard while the
  machine load was 90-105 (test case took 95 s). 564 of 565 other tests passed, including ReaderDemoIntegration. The same test passes alone
  (3.6 s) and passed in the full `make test` run at load ~15 (565 tests passed). Load-sensitive, not a code fault; reported honestly.
  The PERF-WARN lines at that run: loading the page 13.9 s, page script 5.6 s (load ~103).
- `grep -E 'first paint' .build/logs/test-apple-kit.log`:
  - `make test` run at load 15.61: `first paint (work only, excludes main-actor queueing): median 94.8 ms (load 15.61) runs 139.5, 72.5, 156.6, 88.6, 94.8; wall median 2364.8 ms`; work median is inside the 150 ms budget; `PERF-WARN first-paint.wall-median: 2364.8 ms (budget 150 ms, load 15.61)` (wall includes main-actor queueing; recorded in .build/perf-warnings.jsonl, for a quiet-machine perf pass).
  - test-apple-pkg run at load 102.9: work median 207.8 ms, wall median 6914.2 ms, both PERF-WARN (loaded machine, not a measurement).
- `make test` (PLUMB_REQUIRE_FIXTURES=1) + `make lint` + `make cross-backend` as one gate: exit 0 after 84 min (queued behind heavy slots).
  Kit: "Test run with 565 tests in 67 suites passed". Go backend, shell, PlumbClient, designlint, check-catalogs, check-warnings, gofumpt, cross-compile all ok.
- First pass, fresh clone of master (still valid): `--filter ReaderSnapshotCoverageTests` 7 passed; `make test-reader-demo` 5 passed;
  `--filter MermaidRendererTests` 9 passed; `--filter MermaidAttachment` 7 passed; `--filter ReaderTypographyTests` 9; `--filter ContrastTests` 6;
  `--filter StateMatrixTests` 7; `swift test --package-path tools/designlint` 17 tests in 6 suites.
- `grep -rnE 'import (GRDB|Markdown|SwiftTreeSitter)' clients/apple --include=*.swift`: prints nothing.
- `grep -rln WKWebView clients/apple --include=*.swift`: only PlumbRender/Diagrams/OffscreenWebRenderer.swift in our code
  (plus third-party swift-snapshot-testing checkouts under PlumbKit/.build/, build artifacts, not ours).
- iOS checks (`make test-ios` and any simulator work): out of scope for v1.0 (PO rule: no iPhone work before v1.0; lead-67 removed test-ios from `make test`). Not run.
- UI checks (`make ui-reader`: ReaderVerifyTests, ReaderAccessibilityTests, DesignGateTests; `ls design/Renders/m6`): deferred to the UI pass.

## Landing status (honest)
- NOT landed: stopped on the PO instruction to finish ASAP; the PO runs the tests and merges. Branch m6b/29-acceptance is rebased on master (incl. lead-66, lead-67).
- Full gate `make test && make lint && make cross-backend` passed once (exit 0, 84 min) before the last rebases.
- Landing gate attempts after that: (a) failed only on TestRealServesEveryBoundOp/today.ack, the known mp-13 master failure fixed by lead-66; (b) one attempt hit the iOS simulator before lead-67 removed test-ios from `make test` (stopped); (c) the final attempt (iOS-free) failed once in PlumbKit on `demoDiagramIsOneVectorPage(.light)` "making the PDF took too long" at machine load 130-190 (the PDF step exceeded the 60 s hang guard), its flake-retry was then interrupted. That test passes alone and at load ~15; it is load-sensitive. If it recurs on a quiet machine, raise `OffscreenWebRenderer.hangGuard` (60 s) for the PDF step.

## Human waiting list
- Golden PNGs: none produced (UI run deferred): Reader at light, dark, Increase Contrast, Reduce Transparency at 1440x900 and 960x640, en-XA, RTL
  (design/Renders/m6/ after `make ui-reader`, see handoffs/m6b-28.md). Nothing in design/Approved from m6b.
- New snapshot references: committed with the m6b-* tasks (PlumbKit Tests __Snapshots__); ReaderSnapshotCoverageTests passes, so every kind/state/panel has all 4 appearance references.
- SCAFFOLD markers added: none by this task.
- Perf pass on a quiet machine: first-paint wall median (2.4 s at load 15, 6.9 s at load 103) vs 150 ms budget, and the offscreen web view slow-step lines.
