// Package beliefs is the pure belief-trace engine of Session review (belief.trace@1, APP_DESIGN §4.5.22): for one
// agent turn (or a sentence of it) it names the premises the turn relied on, matches each to the lines the agent
// actually read before that turn (quote, then paraphrase, then none found), says how firmly the source states it
// (stated, hedged, or inferred when no source does), finds the earlier agent turn that restated a hedged source as
// fact (in-session certainty inflation, the claimrules escalation test applied to the transcript), lists relevant
// documents the agent never read, chooses the fault class by fixed rules, and proposes copy-only fixes.
//
// Premises come from the refusal engine when the turn is a premise refusal (refusal.Basis, refusal.Extract), else
// from the claim splitter over each sentence (claims.SPO, agent perspective). Fixes are suggestions: applying one
// goes through the human-only judgment ops (refutations.record, documents.annotate).
//
// Pure (P1): no clock, store, git or file read, no AI. The service gathers the reads, the earlier turns and the
// search candidates. Languages: en. Decisions: decisions/sr-02-belief-trace.md.
package beliefs
