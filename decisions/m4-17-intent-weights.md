# m4-17: intent weights and rules

## Context
APP_DESIGN §10.7 gives the weight table, the confidence formula and the taxonomy, but leaves thresholds, the tie order, the basis rule and what the classifier may write unsaid.

## Decision
- Weights are the named constants in engines/intent/weights.go (6, 5, 3, 2 per token, structure 2-3, modality 1). Thresholds the spec does not fix: task density > 0.30 and future-modal ratio > 0.15 (both spec); hex literals >= 5 or any offset-table row; HTTP endpoints >= 2; dated headings >= 2; version headings >= 2 (one stray occurrence must not decide a class).
- Ties: equal scores keep the taxonomy order (readme, architecture, design_proposal, decision, specification, api_reference, guide_setup, plan, todo, investigation, session_notes, agent_instructions, changelog, meeting_notes, test_docs, research, policy, other); the earlier wins. Dated headings give session_notes and meeting_notes +2 each, so a bare dated doc is session_notes and a meetings/ directory makes it meeting_notes.
- Basis: frontmatter when a frontmatter mapping contributed to the winner; path when filename, directory or filename-token evidence did; structure otherwise (also for the two overrides and for "nothing matched": intent other, confidence 0). ai_hypothesis and user are never produced here.
- Overrides: is_lfs_pointer gives lfs_pointer, else is_generated gives generated_reference; both with confidence 1 and basis structure (a fact about the bytes, no scoring). LFS wins because a pointer is never parsed.
- Language: filename, directory, frontmatter and the markup-shape structure features (task density, offset tables/hex, HTTP endpoints, dated and version headings) are language-agnostic. The English heading-word features (adr, investigation, install + shell headings) and the modality cue are skipped when doc_language is known and not English; unknown counts as English (the markdown adapter does the same for claims).
- The agent-instructions adapter id counts as the exact-filename weight for agent_instructions (covers .mdc rule files).
- Not implemented: the "present-tense descriptive -> architecture" modality cue. The adapter has no present-tense feature, and giving every document +1 architecture would turn "other" into a low-confidence architecture. Revisit when the markdown adapter exports one.
- Input.Title is carried but not scored (the table has no title evidence).
- The adapter writes intent, confidence and basis only. SetL1Classification takes all six columns, so stance and lifecycle_base(+basis) pass through the values the row already holds (store defaults on a fresh row); the lifecycle engine overwrites them later.
- Malformed frontmatter JSON in the contents row fails the run rather than being skipped: the store writes valid JSON or none.

## Why
Spec-first, conservative thresholds, deterministic everywhere (sorted slice, stable sort).

## Revisit if
The precision gate in M4 acceptance misclassifies telltale docs, or the markdown adapter adds a present-tense feature.
