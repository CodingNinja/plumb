# m6b-10: how pins are placed in the 28pt gutter

**Context.** §5.7.6: 8pt markers aligned to the first line of their sentence, at most 3 per sentence then "+n"; §5.3.2: the gutter is 28pt and never holds text. m6b-09's ClaimMarkerStack puts "+n" after three markers in a row, which is wider than 28pt.

**Decision.**
- A pin's sentence is found with Foundation's sentence enumeration over the paragraph; the pin sits on the line where that sentence begins. Sentences that begin on the same line share one stack (two stacks on one line would overlap), in source order; ties keep the session's order.
- The row is right-aligned 2pt (`DS.Space.xxs`) short of the text column; marker spacing is what is left once three markers fit (1pt at 28pt), so three markers fill the gutter and never reach the text.
- "+n" (locale-formatted number with a plus sign, the footnote-marker font, label.tertiary) sits right-aligned under the row, 2pt below it. Clicking it reports the first claim it hides.
- Markers centre on the text's optical middle (baseline minus half the cap height of the run's font).
- Block-level overlays (no installed span) sit on the block's first line. A pin whose span starts in an earlier paragraph of the same block draws only there.
- Broken living references draw `FindingDot(.high)`, the severity whose tone is `signal.act` (§4.5.9 line 939). Resolved and unchecked references draw nothing in the gutter.

**Why.** Keeps every marker inside the gutter at every base size without shrinking the 8pt art, and keeps the m6b-09 split (3 then +n).

**Revisit if** design wants "+n" in the row (the gutter would need to be wider) or a different broken-reference glyph.
