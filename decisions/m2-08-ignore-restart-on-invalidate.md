# m2-08: IgnoreOracle restarts its check-ignore process on invalidate
Context: a long-lived `git check-ignore --stdin` may keep the rule files it already read, so a cached-process answer can be stale after a .gitignore edit.
Decision: `invalidate(directory:)` drops cached answers under that directory (prefix match) and marks the session stale; the next query closes it and opens a new one.
Why: correctness over the cost of one process spawn per change; edits are rare relative to queries. The test edits .gitignore and sees the new answer.
Revisit if: a probe shows check-ignore re-reads .gitignore per query (then restart is unnecessary).
