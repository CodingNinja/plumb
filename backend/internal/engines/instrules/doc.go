// Package instrules is the pure instruction-rules engine (APP_DESIGN §10.8, layer L2): the finding rules over the
// directives of agent instruction files. Evaluate takes plain inputs (directives with their origin, the resolved
// references of the agent files, the files' lines and the accepted decisions) and returns finding candidates;
// it never reads the store, git, the ledger or the clock. The adapter in indexer/derive (eng_instrules.go) builds
// the inputs and emits the candidates. Every rule is deterministic: no AI (a conflict the lexicon cannot see is
// M9's ContradictionCheck and is absent here). Decisions: decisions/m5-13-instruction-rules.md.
package instrules
