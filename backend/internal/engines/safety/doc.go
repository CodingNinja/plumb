// Package safety is the pure detector behind safety.agent_directed_text@1 (APP_DESIGN §10.8, §15.4): text in
// documents that is not an instruction file but addresses AI agents (phrase cues, HTML comments addressed to agents,
// invisible Unicode tag characters and bidi controls, document names that carry instructions). It is flag only: the
// per-document flag in the finding evidence is what lowers the authority prior (an edit to M4's authority engine,
// recorded as a Need for the lead). It also emits safety.secret_in_doc@1 (§13.4): a password or key written in a
// document, found by package secrets; only the masked form of a secret ever leaves this package. The package reads
// bytes and paths it is given and nothing else.
package safety
