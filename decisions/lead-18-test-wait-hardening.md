# lead-18: test-wait-hardening

Context: lead-17 found Process.waitUntilExit()/isRunning can block forever on a Swift concurrency thread after plumbd exits (decisions/lead-17-reconnect-subscribe-hang.md). PlumbRenderTests' ReaderDemoDaemon still used both. TodayTestSupport.eventually() defaulted to 5 s and failed a land gate under load.

Decision: copied ProcessExit into PlumbRenderTests/Support; ReaderDemoDaemon records exit via terminationHandler (set before run()), stop() is async and idempotent with deadlines (5 s SIGTERM, then SIGKILL and 5 s), deinit waits at most 3 s and never calls waitUntilExit. eventually() default is now 30 s (already a ContinuousClock deadline, returns as soon as the condition holds). No assertion changed.

Why: no wait may depend on a run loop or lack a deadline.

Revisit if: the test targets can share one support module (then drop the copies).
