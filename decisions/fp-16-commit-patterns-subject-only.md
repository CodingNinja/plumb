# fp-16: commit patterns read the subject line only

Choice: "X instead of Y", "switched from X to Y", "replaced X with Y" and "dropped support for X" make a decision only on line 1 of a commit message. A `Decision:` trailer stays the strong source.
Rejected: trailer-only (loses useful one-line decisions); hiding commit_pattern rows from agent tools (hides the junk but still stores it).
Why: smallest change; long prose bodies produced 31 junk decisions. Adapter version bumped to 2 so indexes re-read.
