// Package decisions is the pure decisions engine of APP_DESIGN §10.10: the deterministic merge of decision
// candidates found in several sources, the extraction and re-checking of assumptions, the supersession of statuses
// and the effective basis of decisions after the ledger's accepted registrations.
//
// It reads nothing: candidates, evidence hashes and registrations are plain inputs, and as_of is not used (L1/L2
// purity). A proposed merge of two decisions that do not meet the rule is AI/hypothesis territory (M9) and is never
// made here: such candidates are kept apart.
package decisions
