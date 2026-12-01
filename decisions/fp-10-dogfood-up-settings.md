# fp-10: how make dogfood-up starts the dogfood daemon

Decided 2026-11-28 (plan row fp-10, decisions/0004 Q1).

- Default folder is ~/.plumb-dogfood-2: the old folder holds an index the current build cannot upgrade. Nothing deletes the old one.
- Settings go to plumbd as -setting flags: index.worktrees (DOGFOOD_START, default recent, or current for a gentle first run), index.branches=default, index.recent_max=16, index.recent_days=7. Flags lock the setting in Settings; to change one, restart with other values.
- checks.off is an option only (DOGFOOD_CHECKS_OFF, default empty): the user, not Plumb, decides which checks to switch off.
- First-index record: dogfood-up writes started-at; the first dogfood-status with a working search writes first-index.txt (seconds, daemon CPU time, load) and prints a PERF-NOTE. It only records, never fails (timing checks only warn). "First index done" is approximated by the first successful search, as plumbd has no done signal the Makefile can read.
