# m5-24: decay statistics

Context: §10.11 decay statistics on first-parent default history; scale rule (millions of commits).

Decision:
- Two engines: `decay` (L1, writes cochange_stats via ViewStore.ReplaceCochange, default snapshot only) and `decay_scores` (L2, ScoreStore.SetDecay). Engine names use an underscore (`decay_scores`), the card's "decay.scores".
- The history is windowed to the last 5000 first-parent commits (decay.MaxWindowCommits) and recomputed over that window each run; rows carry through_commit_oid. Appending by through_commit_oid would need the pending 5-commit/7-day windows and the per-doc base rate stored, which the table has no columns for (no migration in M5). Cost is bounded by the window, not by history.
- Counts start at the doc's first change inside the window (before it the doc may not have existed); a doc with no change in the window counts the whole window.
- "Source" change = a commit touching at least one path that is not a snapshot document. Subsystem scope = commits under the subsystem's root paths; file scope = outbound references/documents/describes edges to files (at most 25 per doc).
- p_D (lift base) = the doc's own (k+1)/(n+4) over all source commits. Intent priors (plan .8, api_reference .6, architecture .35, policy .05) replace p when n < 5.
- decay_sensitivity = highest p over scopes with changes, else the intent prior; decay_risk = highest reported risk (n >= 5, lift >= 1.5), else NULL. Sentence(stat, title) is "Updated after 8 of 10 past changes to Engine Trim; 3 changes since." and empty when not reported. Decay never enters freshness.

Revisit if: the window is too short for slow repositories (raise the constant), or an incremental column is added by a lead-approved migration.
