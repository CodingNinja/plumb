# m6b-11: code wraps in the main flow, "Wrap Code Lines" off included

Context: APP_DESIGN §5.3.2 wants code that does not wrap to scroll horizontally with a 16pt edge fade, and §10.3 wants code to stay attributed text in the main flow (selectable, findable, one NSTextContentStorage). The task card allows the scroll only "if TextKit 2 allows it without leaving the main flow; if it does not, wrap and record the decision".

Decision: every code block wraps, whatever `RenderContext.wrapCode` says. Lines break by character (`byCharWrapping`) at the text column, one paragraph per code line, so a wrapped line stays one fragment.

Why: the reader has one text container, one column wide. A block cannot be given its own wider, scrollable container without either an attachment view (the text is then no longer in the main flow: not selectable with the document, not found by the find bar, not in the source map) or a text container per block (TextKit 2 supports one container per layout manager here). A clipped line (`byClipping`, what DSReaderTypography gives code) would hide code, which is worse than wrapping. So "wrap off" has no different layout to offer.

Revisit if: PlumbRender gets a second text container or a custom NSTextLayoutFragment that lays one code line out at its natural width (then the fade and the scroll are drawn by the fragment and `wrapCode` selects it). Until then View > Reader > Wrap Code Lines changes nothing for code; m6b-26 may hide the menu item if the PO prefers a menu that does what it says.
