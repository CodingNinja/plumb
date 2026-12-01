// Package refusal is the pure refusal engine (refusal.basis@1 and refusal.premise@1, APP_DESIGN §10.18). Given the
// text of a refusal an agent gave, Basis names why the agent says it refused (harness, policy, premise, directive,
// session or unsourced) from ordered cue lexicons, Premise cuts the false premise out of a premise refusal and
// splits it with the claim SPO splitter (agent perspective: "your binnacle" reads as "our binnacle") into the
// premise_pattern_key, and WeakestLink picks the downstream claim that states as fact what only hedged or proxy
// origins support (it reuses claimrules.Escalation).
//
// Pure (P1): no clock, store, git or file read, no AI. A failed split is reported as such, never guessed. The
// lookups against refutations and claims are the on-demand API in indexer/query (refusal.go). Languages: en.
package refusal
