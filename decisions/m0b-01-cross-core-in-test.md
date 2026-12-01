# m0b-01: cross-core is a prerequisite of `make test`

Context: AM1 §4.4 requires the Linux and Windows cross-build to pass on every land. task-land runs `make test`, which did not reach cross-core.

Decision: `test` depends on `cross-core` (after `test-core`).

Why: it enforces the rule at land time with no change to the gate.

Revisit-if: cross-core becomes too slow for the land gate; then move it to a separate CI job.
