# m6b-11: how the code card, line numbers and hover controls are built

Context: TextKit 2 draws one layout fragment per paragraph, and a decoration sees one fragment (`DecorationFragment`: block id and kind, rendered range, frame, first line, column rects), nothing about the rest of the block.

Decision:
- One paragraph per code line (newline between lines is a real "\n"), so selecting and finding code gives the code's own text. The card is drawn in slices: the first fragment rounds the top corners, the last the bottom ones, slices overlap by 0.5pt so a fractional fragment edge leaves no seam. Padding is paragraph spacing: 14 before the first line, 14 + the block gap (14) after the last.
- The card reaches the wide measure and at least 16pt past the text; text stays on the prose column (the m6b-05 handoff left this open). With line numbers it reaches at least the 28pt gutter, where the numbers are drawn right-aligned (11pt, label.tertiary).
- A fragment learns its line from `CodeBlockCatalog`: the extension records each block's line starts while building, and the catalog's host (the reader's installed document and overlays, set by `CodeBlockSupport.attach(to:)`) places the block in the installed text. Without a host the decoration draws one whole card per fragment (no numbers).
- Line numbers show for the whole block while a claim, finding or living-reference overlay points into it (by block id or source overlap); search hits and diff tints do not. The reader repaints only the lines an overlay covers, so the caller of `setOverlays` also calls `CodeBlockPresenter.overlaysChanged()`.
- The language label is drawn by the decoration (top right of the card, label.secondary 11pt). The copy button is one NSButton subview of the reader's text view that follows the pointer (tracking area) to the code block under it, left of the label. Copy writes `RenderCode.text` exactly as the render tree holds it.
- Run source ranges: every line carries the block's range, so the source map treats the block as one non-verbatim span (selection and overlays map to the block's edges, not to a line). The render tree has no offset of the code text inside the fence, and guessing one would map wrongly.

Why: the alternatives (one paragraph with line separators, or an attachment view) either change what copy and find return or leave the main flow.

Revisit if: DecorationFragment gains the block's start and the fragment's line count (then the catalog host is not needed), or the render tree carries the code text's source offset (then runs can map exactly).
