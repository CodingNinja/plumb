### m1-10-filler-skips-enginetrim · 2026-11-13 · M1 · Filler never touches EngineTrim
Context: the filler wrote to Sources/EngineTrim/, so coChange on small recorded 13 of 33 changes instead of 8 of 10.
Decision: planFill drops EngineTrim from the source-target weights and excludes Sources/EngineTrim/ and Tests/EngineTrimTests/ paths from revisions.
Why: the planted timeline must be the only history of that module; the generator is fixed, the expectation is not.
Revisit if: another scenario needs filler activity in EngineTrim.
