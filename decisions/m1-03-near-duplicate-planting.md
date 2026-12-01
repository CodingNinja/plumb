### m1-03-near-duplicate-planting · 2026-11-13 · M1 · How TRIM_PLAN_V2.md reaches J 0.70
Context: §15.4 asks for 70% shingle overlap and containment >= 0.7, which must hold for any seed.
Decision: 300 seeded words are rendered as TRIM_ARCHITECTURE.md; TRIM_PLAN_V2.md replaces every 9th word (from the 15th) with a word outside the vocabulary, with the smallest count whose 5-word-shingle Jaccard is closest to 0.70. The plan throws if |J - 0.70| > 0.03 or containment < 0.70. Expectations record the measured J and containment rounded to 2 decimals. Tests recompute both from the generated files.
Why: Replacing a word destroys exactly five shingles, so the overlap is controlled, not hoped for. J 0.70 is "substantial" (>= 0.50), the near-duplicate cluster comes from containment >= 0.70.
Revisit if: the shingle definition in §10.5 changes.
