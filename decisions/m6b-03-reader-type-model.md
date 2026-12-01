# m6b-03: reader type model

Context: DS.swift (Tokens/) is outside this task's scope, and the spec gives no spacing for some elements.

Decision:
- DS.Reader side padding lives in an `extension DS.Reader` in Typography/DSReaderTypography.swift (sidePaddingMac/Phone/Pad).
- All reader values are the spec's base-15 numbers multiplied by baseSize/15 (no rounding); measure and wideMeasure scale, the 28pt gutter does not.
- Unspecified spacing: block quote, code block and math use the body 14pt after; footnote block 4pt after; list item spacing is tight 4 / loose 10.
- Editorial size is 16/26 at base 15 (16/15 em), applied to body, list items, quotes and math.
- UI scale line spacing = token line height minus the platform font's natural height (never negative); tracking only where the spec gives a number.

Why: rhythm in em keeps proportions at every size; unrounded values make the tables testable.
Revisit if: design review wants pixel-snapped sizes, or specifies code-block / quote spacing.
