// Package tripwires is the pure engine behind decision tripwires (APP_DESIGN §10.10): Suggest derives up to three
// inactive tripwire patterns per rejected or deferred option from its subject tokens, and Check matches the active
// tripwires of the ledger against new dependency facts, added import lines, new or changed document texts and
// proposal texts. A hit carries the decision key, so callers can show the original reasoning (prior_matches), and
// the snapshot-derived hits become decision.tripwire_hit@1 candidates (info). The package reads only what it is
// given: no ledger, store, git or clock access.
package tripwires
