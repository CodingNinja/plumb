// Package attribution is the pure L1 agent-attribution engine (APP_DESIGN §10.2, §9.2, §18.3).
//
// Attribute decides which coding agent made a commit from the commit's own text and identities: rule 2 (Claude Code
// trailers and body marker, recorded as agent_rule "trailers") first, then rule 3 (the embedded, versioned
// AgentSignatures.json, recorded as "signatures"), else no evidence. It never looks at writing style. Bursts groups
// knowledge documents created by one agent kind on one branch in quick succession (decisions/m3b-07-bursts.md).
//
// The package never reads git, the store or the clock.
package attribution
