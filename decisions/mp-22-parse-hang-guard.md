# mp-22: parse hang guard

Context: a 300 KB generated Python file hit the flat 500 ms parse timeout; its symbols were dropped with a WARN.

Decision: the timeout is a hang guard, 500 ms + 1 ms per KB, capped at 10 s (constants in content/pass.go; a base set above the cap, as tests do, is kept). The parse stays cancellable. When the guard fires, one PERF-WARN line is logged at info level (not a WARN) and the row stays source-only/partial_timeout as before.

Why: big and generated files must parse fully; only a real hang should be cut.

Revisit if: the M12 perf pass finds the scale wrong.
