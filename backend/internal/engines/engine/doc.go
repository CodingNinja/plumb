// Package engine holds the types every deterministic engine shares (APP_DESIGN §8.6, §10, §10.0): the static
// Spec an engine declares (layer, the columns it reads and writes, the rules it owns), rule identity and metadata,
// the graph vocabulary (nodes, edges, evidence, tiers) and the finding candidates that rule engines emit.
//
// The package is pure (enginepurity applies): it imports no clock, store, git or operating-system package. The
// contexts an engine receives say what it may depend on. L1Context has no time, clock or ledger field, so an L1
// engine cannot see them (§10.0: "the types don't expose them"); L2Context adds the frozen as_of and the ledger
// hash. Instants are int64: git times in Unix seconds, everything else in Unix milliseconds UTC, as in M3b.
//
// The framework logic is pure too: Validate checks the engine DAG and returns the run order (columns.go holds the
// input and [L2] column tables it uses, checked against index.sql by a test); NewFinding turns a validated
// Candidate into a finding with its Fingerprint, EvidenceHash and explanation JSON; NewRuleSet and ValidateRules
// check the rule catalogue; RenderTemplate fills titles and fix prompts; BumpForInstructionFile is §10.8's +1.
// The layout contract is decisions/m4-01-package-layout.md; the permanent hash layouts are
// decisions/m4-03-fingerprints.md.
package engine
