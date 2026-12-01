# lead-32: heavy slots and gate retry

Context: load average 100-200 on 10 cores, many parallel go test -race / swift test runs, gates needing 3-8 attempts.

Decision: heavy test commands take a machine-wide slot (`tools/agents/slot`, default max(1, ncpu/4), HEAVY_SLOTS overrides); `swift build --build-tests` (shell-test) and test-entropy are wrapped too because they are as heavy as the tests. task-land reruns a failed gate once before exit 3 (run_gate is also used inside the lock); Package.resolved-only dirt is restored before each rebase.

Why: a counting semaphore in the kernel (flock) needs no daemon and frees itself on crash. A single retry converts one flaky failure into a pass without agent tokens; two failures in a row are treated as real.

Revisit if: gates still queue behind each other for long (lower/raise HEAVY_SLOTS), or retries mask a test that flakes more than ~1 in 5.
