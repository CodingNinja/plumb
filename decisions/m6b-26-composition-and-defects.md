# m6b-26: the reader composition, and the defects fixed or left on the way

**Context.** m6b-26 composes the reader (every provider and decoration of PlumbRender), pictures it whole, adds the
coverage and state-matrix gates, and builds PlumbDesign and PlumbRender for iOS. It runs after every package task, so
it may fix defects in PlumbRender and PlumbDesign.

**Decisions.**
- `ReaderComposition` (Composition/RenderExtensions+Standard.swift) is a main-actor class, one per window: it builds
  `extensions` (core task markers, tables, math, Mermaid, code with its card, callouts, footnotes, details and their
  symbols; extras are built with the set before them so a table or code block inside a callout is the real one) and
  `attach(to:)` gives one text view its gutter (decoration, hit view, lens), the code hover controls and the callout
  host. `RenderExtensions.standard` is the same set for hosts that attach nothing. A class, not a static value,
  because the Mermaid provider keeps per-reader state and the gutter and presenter belong to one view.
- `ReaderScreen` defaults to a `ReaderComposition`; the old `extensions:` initialiser stays for a screen over a plain
  set (the existing screen snapshots use `.core` and would otherwise change). Overlays of a composed screen go through
  the gutter (`show`), the session's claims lens and AI switch drive the gutter's lens and AI filter. The session still
  takes `extensions:` itself: the host builds it with `composition.extensions`.
- The Mermaid zoom sheet is the chrome's (m6b-27): the composition takes `onMermaidZoom` and defaults to doing nothing.
- StateMatrix.yaml uses a small subset of YAML; the test target has no YAML dependency (Package.swift is the wiring
  task's), so `StateMatrix.parse` reads exactly that subset and names the line it cannot read.
- Reader cell "partial" is the progressive source view ("More of the source loads as you scroll."): 4.5.24 says
  "render what is known and name what isn't", and that is the only Reader state that names something not yet loaded.
- iOS: `TableAttachmentProvider.writeToPasteboard` has an iOS body (UIPasteboard), `RenderExtensions.swift` imports
  Foundation, and the inspector's link buttons use `inspectorLinkStyle()` (`.link` is macOS-only). Nothing else needed
  a guard; the composition itself is macOS-only (the iOS reader is M10).

**Defects fixed.**
- `ReaderTextView.insertAccessory` measured the accessory with `NSHostingView.fittingSize`, which ignores the width
  just set and lays text out unwrapped, so the unfolded evidence card (m6b-22) drew 57 pt taller than the room made for
  it and overlapped its neighbours. It now measures with `NSHostingController.sizeThatFits(in:)` at the column width.

**Defect found and left (needs a human to re-record references).** Without an image of its own, an `NSTextAttachment`
draws AppKit's generic document icon wherever its hosted view is not on screen, which is every table, math block and
task marker in an offscreen snapshot (the "grey curl" m6b-04, m6b-12, m6b-14 and m6b-15 noted). Overriding
`ReaderTextAttachment.image(forBounds:textContainer:characterIndex:)` to return `NSImage(size: imageBounds.size)` makes
it go away (tried and verified on the composed page). The fix is NOT in this commit: it changes 16 committed references
that agents may not re-record (ReaderSnapshotTests core-blocks-1440/960, ExtrasSnapshotTests extras, MathTests
math-reader; 4 modes each) and the new composed references would change too. The composed references here show the icon
where those do.

**Revisit if** a human approves re-recording those references (then apply the override and re-record the composed ones
too), or the iOS reader (M10) needs the composition on iOS.
