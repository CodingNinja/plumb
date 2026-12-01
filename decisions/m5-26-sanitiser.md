# m5-26: sanitiser

Context: §12.7 and invariant #16 need one shared filter for agent-facing text.
Decision: pure package engines/sanitize with Valid, Paths, Name, Count; hand-written ASCII check (no regexp, so no `$`-before-newline pitfall). Templates are Go constants here, replacing PlumbCore/AgentText (AM1). Count text keeps the spec wording "+N docs with unusual names" (no singular form).
Why: capsules and the briefing share it; byte-wise check rejects unicode look-alikes, bidi and control characters.
Revisit if: the spec wants singular wording or ".." segments rejected.
