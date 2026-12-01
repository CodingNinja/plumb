# m4-21: integrity findings (engine-integrity)

## Context
Five finding rules of §10.5 read the link resolutions: integrity.broken_link@1, broken_anchor@1, case_mismatch@1,
link_to_renamed@1, missing_reference@1. The pure engine is `engines/integrity`, its adapter `indexer/derive/eng_integrity.go`.

## Decisions
1. **Mapping.** missing_file on a link (every kind but path/symbol/url/command mention) -> broken_link, or link_to_renamed
   when lineage gave renamed_to (suggestion = the new path, exact); missing_anchor -> broken_anchor (suggestion = the
   closest heading anchor of the target doc, as path#anchor); case_mismatch -> case_mismatch (suggestion = the exact-case
   path from the resolution); path_mention missing_file and symbol_mention missing_symbol -> missing_reference. A path
   mention with renamed_to stays missing_reference (card), and its fix prompt says where the file now lives.
   ok_not_checked_out, ambiguous, outside_repo, ignored_target and external statuses are never findings (§10.17).
2. **Suggestions.** Closest existing file of the same directory and the same extension, by edit distance between the
   stems; at most 50% of the longer stem (`MaxSuggestionDistanceShare`), ties to the smallest path; none otherwise (the
   fix prompt then says no close match exists). A wikilink (no directory) searches the whole tree by stem.
3. **Severity.** missing_reference is high when the intent is architecture, specification, api_reference or
   agent_instructions, or authority_label is source_of_truth, else medium; the other rules have fixed severities.
4. **agent_instructions documents are skipped** for links and references: M5's instructions.dead_reference@1 and
   instructions.command_mismatch@1 report them (the expectations list only the instruction rules on CLAUDE.md and
   AGENTS.md and integrity is scored exactly).
5. **Keys.** subject_key = doc uid, evidence_key = "<content oid>:<link ordinal>" (survives line shifts and unrelated edits
   in other documents). Evidence = the link (path, line, raw excerpt); the original-file byte range is in evidence.detail
   (start_byte, end_byte) and in the fix prompt.
6. **Fix prompts** render through engine.RenderTemplate. The §10.12 missing_reference prompt names the commit and date of
   the deletion; link resolutions do not carry them, so v1 omits that clause and keeps the renamed/replacement clauses.
7. **Authority label** (snapshot_documents.authority_label) has no store reader in M4's interfaces. The adapter reads it
   through an optional `AuthorityLabelOf` on env.Scores (the derivetest fake has it) and treats its absence as "no label",
   so severity then follows intent alone. The spec declares the read, so the runner orders integrity after authority.

## Revisit if
The authority engine (m4-25) or the scores store gains a label reader: replace the optional interface by it. A rule needs
the deletion commit: add it to the resolution or read lineage here.
