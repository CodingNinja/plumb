// Package briefing is the pure deterministic briefing (APP_DESIGN §4.5.2 and §11.8 stratum 0) and the SessionStart
// text (§12.7). Brief turns plain inputs into a JSON-able Briefing; SessionStart renders at most MaxTokens tokens of
// constant-template text in which repository-controlled strings appear only as paths through the sanitiser.
// No clock, git, ledger or store read happens here (L2 purity): the adapter in indexer/derive gathers the inputs.
// Decisions: decisions/m5-28-briefing.md.
package briefing
