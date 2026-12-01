# m6b-05: reader column geometry and wide blocks

**Context.** APP_DESIGN §5.3.2: measure at most 560pt at 15pt (scales with base size), wide blocks up to 840pt centred on the column, a 28pt gutter left of the measure, side padding of at least 32pt (Mac). The spec doesn't say how a narrow window splits the space, or how TextKit 2 shows blocks wider than the text.

**Decision.**
- `ReaderColumnLayout` (platform-neutral): the column is centred. Each margin is at least side padding + gutter, so the gutter fits inside the left margin and the column stays centred. Measure = min(scaled 560, width - 2*(padding + 28)). Wide = max(measure, min(scaled 840, width - 2*padding)), centred on the column.
- The text container is exactly the measure wide (`widthTracksTextView = false`, `lineFragmentPadding = 0`), and its inset is the column's left edge. The rounding of a tracking container could otherwise make it 561pt.
- Block attachments take the line's slot in the text; their hosted view overhangs to the wide measure, centred on the column. `ReaderNSTextView.hitTest` sends clicks in the overhang to the attachment's view. Paragraph styles are not rewritten for the column, which would mean re-bridging on every resize.
- Decorations get gutter, column and wide rects in fragment coordinates. The fragment's rendering surface grows to the gutter and the wide column. Quote bars sit at the column edge plus 16pt per level and span the fragment's height. The rule is 64 x 1pt, centred in the column and in the fragment.

**Why.** No re-install or attribute rewrite on window resize. The gutter never holds text. Wide content needs no NSTextTable.

**Revisit if** code blocks (m6b-11) need their text, not just the background, out to the wide measure (then add a per-paragraph indent in the bridge for wide kinds), or the iOS host (M10) needs another split.
