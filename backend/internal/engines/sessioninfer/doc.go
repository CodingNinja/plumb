// Package sessioninfer is the pure engine that infers agent sessions Plumb was not told about (APP_DESIGN §12.8,
// detection "inferred"): no hooks reported them and no MCP client announced itself, but the repository shows the
// signs an agent leaves.
//
// Infer reads commits (with their L1 agent attribution from engines/attribution), file writes (with when each file
// was saved) and the windows of hooked and MCP sessions. It splits the events into stretches of work at idle gaps
// longer than 15 minutes, scores each stretch with the §12.8 signals and keeps the stretches that reach 0.6:
//
//	signal                                                weight
//	a commit names the agent (trailer, signature)         0.9
//	work on a branch named claude/, codex/, cursor/, ...   0.4
//	8 or more files saved within 60 seconds                0.5
//	2 or more new agent-style notes (*_SUMMARY.md, ...)    0.3
//
// Weights combine as 1 − Π(1 − wᵢ), each signal counted once. Events inside a hooked or MCP session's window belong to
// that session (it wins), so they never feed an inferred one. Every session carries its signals and the reason in
// plain words.
//
// The "user input idle" and "agent app frontmost" signals of §12.8 need the Mac app and are not part of this engine.
//
// The package never reads git, the store or the clock.
package sessioninfer
