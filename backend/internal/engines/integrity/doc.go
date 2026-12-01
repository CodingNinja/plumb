// Package integrity is the pure integrity-findings engine (APP_DESIGN §10.5, layer L2): from the link resolutions of
// a snapshot it proposes the candidates of integrity.broken_link@1, integrity.broken_anchor@1,
// integrity.case_mismatch@1, integrity.link_to_renamed@1 and integrity.missing_reference@1, each with an exact
// suggestion where the tree gives one and a deterministic fix prompt.
//
// It never reads the store, git or the clock; the adapter in indexer/derive (eng_integrity.go) joins the links with
// their resolutions and the documents' facts. Documents of intent agent_instructions are skipped: M5's
// instructions.dead_reference@1 and instructions.command_mismatch@1 report them. Decisions:
// decisions/m4-21-engine-integrity.md.
package integrity
