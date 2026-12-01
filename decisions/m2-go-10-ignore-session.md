# m2-go-10: IgnoreOracle session shape
Context: the Swift oracle restarted check-ignore on invalidate (decisions/m2-08-ignore-restart-on-invalidate.md). Go keeps that rule.
Decision: one session of `check-ignore --stdin -z -v -n`; answers cached per directory (dir -> base name -> bool); `Invalidate(dir)` drops cached answers at and below dir ("" = all) and closes the session, the next query opens a new one. A query is ignored only when the record has a source and a pattern that does not start with `!`. A cancelled query closes the session (a blocked read cannot be interrupted otherwise); the next query reopens it. The session context is `context.WithoutCancel` of the opening query's context.
Why: correctness over one spawn per edit; -n makes every input answer with exactly four NUL fields, so the reply length is known.
Revisit if: a probe shows check-ignore re-reads .gitignore per query (then restart is unnecessary).
