// Package derive runs the deterministic engines over a repository's index (APP_DESIGN §8.6 engine DAG, §10, §10.0).
//
// The engines themselves are pure packages under internal/engines; this package is their orchestration. Each engine
// has one adapter file here, eng_<name>.go, owned by that engine's task: a type implementing Engine that reads store
// records through the Env, converts them into the engine's plain inputs, calls the engine and writes its outputs
// only to the columns its Spec declares. The file registers its engine from func init() with Register, so no task
// edits a shared list; the runner orders engines by the Spec DAG with ties broken by name, so registration order
// never matters.
//
// Files: contract*.go (the Engine/Env contract, m4-01 and m4-02), runner* (m4-06), reextract* (m4-12), purity*
// (m4-07), eng_<name>.go (one per engine) and derivetest/ (m4-05). The layout is decisions/m4-01-package-layout.md.
package derive
