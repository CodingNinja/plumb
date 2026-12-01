// Package judged is the pure lifecycle_judged / lifecycle_final / is_session_artifact engine (APP_DESIGN §8.6 and
// §10.7, layer L2).
//
// Judge gives lifecycle_judged: the newest human doc override's lifecycle (or supersession), else lifecycle_base.
// Resolve gives lifecycle_final in the order of §10.7: the override, then a lifecycle_base that is not active, then
// needs_review (freshness band stale, validity evidence_broken or drifted), then draft (created by an agent less than
// seven days before as_of, no inbound link, no human commit since), then active; the basis names the step that
// decided. SessionArtifact decides is_session_artifact.
//
// It never reads the store, git, the ledger or the clock: the adapter in indexer/derive (eng_judged.go) passes plain
// values and the injected as_of in Unix milliseconds. Decisions: decisions/m4-26-engine-judged.md.
package judged
