### m2-02-nonzero-exit-throws · 2026-11-13 · M2 · GitRunning.run throws on any non-zero exit
Context: The m2-01 contract has both `GitOutput.exitCode` and `GitError.nonZeroExit(code:stderr:)`, without saying which a non-zero exit produces.
Decision: `ProcessGitRunner.run` throws on every non-zero exit, classified by `GitFailure.classify`: `dubiousOwnership`, `notARepository`, else `nonZeroExit(code:stderr:)`. A returned `GitOutput` therefore always has `exitCode == 0`. `records` yields what git wrote, then throws the same classified error.
Why: Callers can never parse the output of a failed command by accident; commands where exit 1 is an answer (`diff --quiet`, `merge-base --is-ancestor`, `fsmonitor--daemon status`) catch `.nonZeroExit(code: 1, …)`.
Revisit if: a consumer needs stdout of a non-zero exit; then add accepted exit codes to `GitRunOptions` (a Core change, through the lead).
