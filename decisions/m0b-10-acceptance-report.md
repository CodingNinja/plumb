# m0b-10: M0b acceptance report

Context: the M0b exit check (AM1 §9, §10) run in a fresh `git clone` of master at 25a1dcf.

Decision: M0b is accepted. `make test`, `make lint` and `make cross-core` are green in a fresh clone, and the
verify files V51, V52, V53, V56, V57, V58 and V59 each start with a `Result:` line (pinned by
`core/tests/integration`). V54, V55 and V60 are outside M0b's list.

Why: see the handoff for commands and key lines. Known soft spots are listed there, not fixed here.

Revisit if: the V57 idle re-measure, a GRDB baseline for V52, or a Developer ID and Sparkle run for V58 changes an answer.
