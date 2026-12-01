# qa-07b: `<details>` blocks draw no disclosure chevron (ENG-15)

Spec (APP_DESIGN §10.3, decisions/m6b-15-extras-model.md): a `<details>` block is a summary line led by a disclosure
chevron, with the body always shown (the reader has no collapse state to rebuild from).

Problem: the chevron did nothing when clicked and VoiceOver said "Expanded". A mark that promises an action the block
does not have breaks the "every mark explains itself" rule (CLAUDE.md).

Decision (audit fix, "build collapse or drop the chevron"): drop the chevron. The summary stays bold and the body stays
indented under it, always shown, so no text is hidden. Collapse needs per-block state that survives a rebuild of the
text; that is a separate task. When it lands, bring the chevron back with it.

Spec delta for PO approval: §10.3 "led by a disclosure chevron" becomes "a bold summary line" until collapse is built.
`AttachmentKind.disclosure` and its symbol provider stay in the code, unused, for that task.
