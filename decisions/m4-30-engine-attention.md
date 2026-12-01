# m4-30: attention engine (L2)

## Context
APP_DESIGN §10.12 names the sources and the priority formula but not the numbers; the card says to record them.
Package `backend/internal/engines/attention` (pure), adapter `indexer/derive/eng_attention.go`.

## Decisions
- **Severity weights** (named constants in weights.go): critical 8, high 4, medium 2, low 1, info 0.5. Items without a
  severity: new doc 1.5, significant change 2.5, re-attachment tie 3.0.
- **Recency** = 0.5^(age_days / 14), floor 0.1; age = as_of minus the commit time (a finding: the commit that first
  showed it; a doc: its last-changed commit; a tie or an item with no commit: 1.0). Decay sensitivity is the parameter
  `Input.Decay` (missing = 1.0, `DecayNeutral`); M4 passes none, M5 fills it.
- **Intent sensitivity** per §10.11: agent_instructions 1.3, api_reference/specification 1.2, architecture 1.1,
  plan 0.6, changelog/session_notes 0.2; the spec lists no value for the other intents, so they are 1.0 (the guide
  value). Authority defaults to 50 (factor 1.0) for a doc with no score or a finding with no doc.
- **Open finding** = effective state (`Ledger.EffectiveState`: newer of human and companion, tie to human, agent never)
  is confirmed or suspected; no ledger row falls back to the finding's default state; a closed state with
  `reopen_on_change` and a different evidence hash reopens. The state is looked up under the finding's ledger
  fingerprint (fingerprint_aliases), so states follow doc_aliases. Suppressed findings (suppression_matches) are
  never items. The item's payload carries the state and its actor.
- **New / changed docs.** The reader's seen content per doc is the newest inbox mark over every actor (tie: greater
  actor id), marks of an alias counted for the canonical doc. No mark = `newdoc:<doc>@<oid>`. A mark naming another
  content = `change:<doc>@<oid>` only if significant: max(lines added, lines deleted) >= 15% of the current line count
  (a modified line counts once), a section added or removed, a claim value changed, or the intent changed. The
  measures sum the revisions newer than the revision that produced the seen content; a seen content that is not in
  the history is unmeasurable and counts as significant ("changed").
- **Intent change** re-classifies the seen and the current content with the L1 classifier (same path). **Lifecycle
  change is not detected in M4**: lifecycle needs the graph of its time and nothing stores a past lifecycle; the pure
  package has `Change.LifecycleChanged` and the adapter leaves it false. M5 can set it when it stores history.
- `revisions.claims_changed` is read but not declared in Spec.Reads: it is not an input column (a later M3b pass
  fills it) and `engine.Validate` would refuse the read. NULL counts as 0.
- **New key form** `reattach:<alias>` for a re-attachment tie (one item per tied ledger doc id), payload: alias, method,
  judgments (verifications + doc overrides + suppressions targeting the alias), candidates (doc, path), and the
  title "Re-attach N judgments to A or B?".
- Fix prompts: the finding's stored, already rendered `fix_prompt_template` goes into the payload as `fix_prompt`
  (with summary and suggestion).
- Spec reads `suppression_matches.fingerprint` (written by m4-29), so attention runs after suppression matching.

## Why
Defaults follow the spec where it gives a value and the simplest monotone choice where it does not; all are
constants in one file for M5 to tune.

## Revisit if
M5 adds decay statistics, the attention budget or quiet start; the weights prove too flat on a real repository; a
past lifecycle becomes available.
