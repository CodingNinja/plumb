# m6b-13: Mermaid to vector PDF, the offscreen web view

## Context
APP_DESIGN §10.3 and BUILD_PROMPT §3 never-break #1 allow exactly one WKWebView: offscreen, to turn Mermaid into a vector
PDF. The card fixes the shape (OffscreenWebRenderer, MermaidRenderer, cache, extension, provider); these are the choices
inside it.

## Decisions

1. **Pinned Mermaid 12.3.0**, `dist/mermaid.min.js` (the self-contained IIFE) from the npm tarball
   `https://registry.npmjs.org/mermaid/-/mermaid-12.3.0.tgz` (tarball integrity checked against the registry's
   sha512). sha256 of the file: `336df803d87a38b70a01e736e666c8f7601d2ce42f5e47c8fafe5d721074b9a3`. Licence MIT,
   recorded with both in `Resources/Mermaid/LICENSE`. A test pins the sha256, so a changed bundle fails.
2. **Network block.** A compiled `WKContentRuleList` (`block` on `.*`, then `ignore-previous-rules` for `^about:` and
   `^data:`; content-blocker regexes have no alternation, hence two rules), a non-persistent data store, and a navigation
   delegate that allows only our own `loadHTMLString(_:baseURL: nil)` and cancels everything else. Tests: a loopback
   listener sees zero connections from an `<img>`, a stylesheet, a `fetch`, and a Mermaid label with an `<img>`; a control
   request from the test itself is counted, so zero is meaningful. `location.href` and `location.assign` do not leave the page.
3. **Scripts only from bundled files**: the pinned Mermaid and `plumb-mermaid.js` (the glue). The diagram source,
   CSS variables and theme config reach the page as `callAsyncJavaScript` arguments, never spliced into script text, so a
   diagram cannot inject script. Mermaid runs with `securityLevel: 'strict'`.
4. **One page, reused.** The big script is injected once per page load (document key = renderer version), later
   diagrams render in the same page; a timeout discards the web view because a hung script cannot be cancelled.
   Jobs are serialised (FIFO) on the main actor.
5. **Crop.** See decisions/verify/V13.md: SVG at the origin at its viewBox size, view resized to it, one timer tick,
   `createPDF(rect:)`. The glue sets explicit width/height on the SVG and clears its background.
6. **Theme.** `theme: base` with `themeVariables` taken from `DSColorTable` for the chosen colour set (light and dark
   used; high-contrast variants exist in `MermaidTheme` for free), plus the `--ds-*` custom properties from `DSCSS` in
   the page (§5.4), used by a small `themeCSS`. Opaque tokens only: Mermaid's colour maths cannot take alpha.
7. **Cache key** = `sha256(source NUL theme NUL version)` where *theme* is the theme's name plus every variable
   (so a token change is a new key) and *version* is `mermaid-12.3.0/pipeline-1`; bump `pipelineRevision` when the
   glue or crop logic changes the output. Stored by `DiagramCache` (protocol; default `FileDiagramCache` at
   `<Caches>/Plumb/Diagrams/<key>.pdf`, via `FileManager.urls(for: .cachesDirectory)`; keys must be hex, so a key
   cannot leave the directory). Same-key renders in flight are shared. The wire `diagram_key` (hash of source only) is not
   the cache key because it ignores theme and version; the provider still carries it in the descriptor.
8. **Tests run under swift-testing.** `@MainActor` swift-testing tests do pump what WebKit needs (the web view loads,
   evaluates and prints inside `swift test`), so no XCTest expectations were needed.
9. **Well and zoom.** `MermaidWellView` (macOS; `bg.sunken`, radius 12 as a local constant because §5.3.2's 12 is not a
   `DS.Radius` step, padding `DS.Space.l`) draws the PDF with `NSImage` (vector, scaled down to fit, centred) in the theme
   of the view's appearance, and re-fetches the other theme when the appearance changes. The zoom action is a callback
   (`MermaidZoomRequest`: block id, source, PDF, size) the host turns into a sheet; clicking the diagram or its button
   fires it. Failure shows the source in the reader's code font and the caption from `Diagrams.xcstrings`
   (`diagram.failure %@`, a typed argument).

## Revisit if
- Mermaid is upgraded (re-pin, re-hash, bump `mermaidVersion`, rerun the demo tests) or a diagram type needs
  `foreignObject`-free labels (not seen in the demo flowchart).
- The hardened-runtime build (m6b-27) shows WebKit needs a JIT entitlement.
- The reader wants high-contrast diagrams: pass `.lightHighContrast`/`.darkHighContrast` to `MermaidTheme`.
