# m5-15: safety.agent_directed_text@1 design

Context: flag-only L2 rule for agent-addressed text in non-instruction docs.
Decision: pure package engines/safety scans original bytes (bounded to 4 MiB, lines to 4 KiB) for four kinds, one finding per doc and kind (evidence key = kind): phrase cues (en lexicon as regex data), HTML comments with an agent word plus a directive word, Unicode tag chars (U+E0000-E007F) and bidi controls (U+202A-202E, U+2066-2069), and file names that match a phrase cue. Severity high, observed. Docs with intent agent_instructions are skipped. evidence.detail carries agent_directed=true, count and up to 5 examples: the per-doc flag the authority prior reads.
Why: tag/bidi scalars are language-free so the rule has no language restriction; the phrase cues are English only.
Revisit if: false positives on prose that quotes injection phrases (code fences are not yet excluded).
