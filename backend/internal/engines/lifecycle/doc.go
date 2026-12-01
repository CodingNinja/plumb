// Package lifecycle is the pure stance and lifecycle_base engine (APP_DESIGN §10.7, layer L1) with the plan
// completion rule (§10.6) and the direct supersession edges (rule lifecycle.supersedes@1).
//
// Given one document's intent, frontmatter, path, plan task counts, commit times and the explicit supersessions
// found for it, Stance and Base return the stance and lifecycle_base with the basis string that explains each.
// Supersession here is direct only (frontmatter, ADR status, a link sentence); the structural "probably
// supersedes" belongs to the topics engine (L2) and never reaches lifecycle_base.
//
// It never reads the store, git or the clock: time is plain Unix seconds from the commits, so the result is L1
// (the same repository gives the same bytes). The adapter in indexer/derive (eng_lifecycle.go) builds the inputs.
// The decisions are in decisions/m4-18-lifecycle-rules.md.
package lifecycle
