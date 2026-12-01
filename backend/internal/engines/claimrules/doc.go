// Package claimrules is the pure rule set over claims (APP_DESIGN §10.9): provenance.claim_lost_evidence@1,
// consistency.claim_value_conflict@1 and provenance.certainty_escalation@1. It takes plain claims, their states,
// the authority label and creation time of their documents and the verification facts the adapter distilled from
// the human ledger view, and returns finding candidates. It reads no clock, store, ledger, git or file (P1); line
// numbers come from newline offsets the adapter supplies.
//
// Contract: Escalation(pairs) is exported so the refusal weakest-link check (m5-10) applies the very same test
// to a pair (hedged origin, asserted later claim) that this package applies to every pair of a snapshot.
package claimrules
