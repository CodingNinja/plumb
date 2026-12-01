# m6b-10: Claims lens underlines are a Plumb rendering attribute drawn by the gutter decoration

**Context.** §5.7.6 asks for lens underlines 3pt below the baseline, 1.5pt thick, dashed for unsupported and AI-extracted claims, plus 6-10% tints. §10.3 and the task card say overlays are rendering attributes on NSTextLayoutManager, so the lens toggles without re-rendering. TextKit 2 rendering attributes can set an underline's style and colour but not its offset or thickness.

**Decision.** `ClaimsLensStyle` (a `ReaderOverlayStyling` over the view's base style) gives each claim two rendering attributes: the system `.backgroundColor` at 8% of the state colour (the tint), and `plumb.claimsLens.underline` with the claim state's raw value. `GutterDecoration` (gutter layer, drawn after the text) reads that attribute through `enumerateRenderingAttributes` and strokes the underline at baseline + 3pt, 1.5pt wide, with the hypothesis dash `DS.Stroke.style(for: .hypothesis).dash` for unsupported/AI. Toggling the lens swaps `ReaderTextView.overlayStyle`; the storage, content storage and document stay the same objects (tested).

**Why.** The geometry is the spec's exactly, the underline still comes from a rendering attribute (so it follows `setOverlays` and the style swap like every other overlay), and nothing in the text storage changes. The native `.underlineStyle` would draw TextKit's own offset and thickness.

**Revisit if** TextKit gains rendering-attribute underline offset/thickness, or TextKit starts drawing unknown rendering attribute keys.
