### m2-06-ls-files-untracked-shape · 2026-11-13 · M2 · IndexLister tells staged from untracked records by prefix shape
Context: `ls-files -z -s --cached --others` prints `<mode> <oid> <stage>\t<path>` for index entries and the bare path for untracked ones, with no tag (`-t` would add one but the spec fixes the command).
Decision: a record is staged only if it matches six octal digits, a 40/64 hex oid, one stage digit 0-3, and a tab; otherwise it is an untracked path.
Why: Exact-shape matching over bytes, no regex. A real untracked file named like a staged prefix would be misread; accepted as unrealistic.
Revisit if: such a path shows up, then add `-t` (a one-letter tag per record).
