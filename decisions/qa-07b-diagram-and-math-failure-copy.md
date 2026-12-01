# qa-07b: plain failure sentences for diagrams and formulas (ENG-05)

Was: "Diagram couldn't render: <Mermaid's or WebKit's message>" and "Formula couldn't render: <SwiftMath NSError text>".
Now, under the source as written:

- Mistake in the diagram: "This diagram has a mistake, so it can't be drawn. Its code is shown above as written."
- Drawing failed (web view fault, timeout, bad PDF): "Plumb couldn't draw this diagram just now. Its code is shown above.
  Try again." with a Try Again button and menu item.
- Formula: "This formula has a mistake, so it can't be set. Its TeX is shown as written."

The raw message is not in the sentence. It is the tooltip's second line ("What the diagram tool said: ...") and the
context menu's "Copy Details" (diagrams). `MermaidWellState.failed` gained `canRetry`; `MermaidError.canRetry` is true
for renderer faults and false for a diagram Mermaid rejected. Formulas have no retry: the same TeX always fails.

Other decisions in this task, by Apple convention:
- The "Drawing diagram..." spinner appears after 150 ms (lead's reader convention), is words-only under Reduce Motion.
- Diagram text size follows the reader size: 14 pt at the default 15 pt reader text, scaled in half points.
- Increase Contrast: diagram, math failure and callout cards get a 1 pt strong separator border; diagrams use the
  existing high-contrast Mermaid colour sets.
- A diagram's size is kept beside its cached picture (`<key>.size`, a few bytes, keyed by source and text size, not
  colours), so a relaunch reserves the right room before drawing.
