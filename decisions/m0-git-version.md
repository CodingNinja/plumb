### m0-git-version · 2026-11-13 · M0 · Machine git is 2.40.1
Context: BUILD_PROMPT §4: git >= 2.36 required, >= 2.45 recommended (V31).
Decision: Continue with git 2.40.1. `make doctor` warns. The Brewfile does not install git; M2 probes `GIT_NO_LAZY_FETCH` behaviour at discovery and records the result in V31.
Why: 2.40.1 meets the hard minimum, and the version affects only partial-clone behaviour.
Revisit if: the M2 partial-clone invariant fails on 2.40.1 (then install a newer git).
