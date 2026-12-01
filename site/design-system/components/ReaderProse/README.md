Long-form text on paper: the way Plumb sets a document, and the way the website sets articles, changelogs and legal pages.

Hand-written from `Typography/DSReaderTypography.swift` and the reader rules in `design/workshop/02-visual-design-system.md` (Technical mode at the default 15px base).

## Rules
- **Paper is for knowledge.** Reading text sits on solid `ds-bg-reader`, never on a translucent or blurred surface.
- Measure is `ds-reader-measure` (560px) at most. Tables, code and images may break out to `ds-reader-wideMeasure` (840px).
- The H1 is serif; H2 to H4 are sans semibold. There are no capitals and no underlined headings.
- Links are `ds-accent` with no underline at rest and a 1px underline on hover.
- Code blocks: `ds-bg-sunken`, no border, radius `ds-radius-m`, 14px by 16px padding, horizontal scroll inside the block. Syntax colours follow Xcode's default theme on purpose.
- Tables: no zebra stripes; a `ds-separator-strong` rule under the header and hairlines between rows; numbers right-aligned with tabular digits.
- A horizontal rule is a 64px centred line, never full width.
- Words are never hyphenated (technical terms must not split).

## You provide
Semantic HTML inside `<div class="pl-prose">` on a `pl-paper` ground.
