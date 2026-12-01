# m6b-15: how the extras are modelled

## Context
Callouts, footnotes, `<details>`, images and the inline HTML subset (APP_DESIGN §5.3.2, §10.3). M6a's tree already
classifies callouts (`callout` block with `callout_kind`, `raw_type`, `title`), so no Swift ever looks for `[!NOTE]`.
There is no image-bytes op, no collapse state in `RenderContext`, and no footnote slug.

## Decisions
- **Callouts**: one block, title line (glyph attachment + semibold title, default title from the type) then the body.
  The card and 3pt bar are `CalloutDecoration` (a FragmentDecoration, tint 7% / 12% dark, radius 10); the text is only
  inset 16pt (14pt right) with 12pt padding. Obsidian types the tree reports as `other` borrow the closest GitHub family
  (`CalloutStyle`). Title text stays reader.text (contrast); the glyph carries the tint.
- **Body blocks** of callouts, footnotes and details: paragraphs go through `ExtrasInlineRenderer`, other kinds through
  `RenderTreeBuilder` with a `nested` extension set (default `.core`; `ExtrasSupport(nested:)` lets the composition pass
  code and tables). Every run is stamped with the holder's block id, so decorations key on it.
- **Footnote links**: a footnote has no slug, so the marker's `LinkTarget` is `kind .link`, `rawTarget "[^label]"`,
  `resolution.anchor` = the definition's block id (status `.ok`). A reference without a definition is plain text (no
  link). m6b-24 and the reader resolve it with `document.block(id:)`.
- **Details** always show their body (chevron.down). The reader has no collapse state to rebuild from; hiding text
  nobody can open would lose it. Revisit when `RenderContext` gains a collapsed-blocks set.
- **Images**: glyph attachment + alt caption in label.secondary (file name when no alt); remote images add
  "Remote image not loaded" and `network.slash`. The caption keeps the image `LinkTarget`, so a broken path draws the
  broken underline. No bytes: M6a has no op for them (lead to add one); the app fetches no URL.
- **Inline kinds in ordinary paragraphs** go through `ExtrasInlineRenderer` only when the extras are installed
  (`InlineRenderer.extras`, set by RenderTreeBuilder from the `.imageGlyph` provider); otherwise output is as before
  (lead grant for InlineRenderer.swift and RenderTreeBuilder.swift, one line each).
- Raw HTML blocks need no builder: the core fallback already shows them as dimmed source.
- SF Symbol names live in `CalloutStyle` / `ExtrasSymbolProvider` (PlumbDesign is out of scope); move into DS.Symbol later.

## Revisit if
The tree adds collapse state, an image-bytes op, or footnote slugs.
