# lead-70: reader code blocks scroll sideways, wrap at token boundaries, pretty-print JSON

Context: a JSON block in the Reader soft-wrapped in the middle of tokens (`"slnt":"h` / `igh"`). APP_DESIGN §5.3.2
(line 1756) wants code blocks to scroll horizontally with a 16pt edge fade, §6.5 (line 2207) mentions "Wrap lines".
decisions/m6b-11-code-wrap.md had parked the scroll ("wrap, record the decision") until a custom layout fragment could
lay one code line out at its natural width. This task is that revisit. Everything is display only: Plumb never writes
the repository (P3), the source text, Copy code and the catalog `source` stay exactly as written.

## 1. Default: no wrap, horizontal scroll with a 16pt edge fade

- `RenderContext.wrapCode` now defaults to false (View > Reader > Wrap Code Lines starts unchecked).
- No-wrap lines use `byClipping`: TextKit 2 lays the whole paragraph out as one line fragment (glyphs run past the
  column), so no layout change. `ReaderLayoutFragment` draws the line through a window the decoration supplies
  (`FragmentDecoration.textWindow`): clipped to the card's inner width (16pt padding each side, so it uses the wide
  measure) and shifted left by the block's scroll offset. `CodeScrollFade` (a gutter-layer decoration, drawn after the
  text) fades bg.sunken over 16pt at each edge where more code is hidden.
- Scroll offset lives in `CodeBlockCatalog` per block id (clamped at draw time); a horizontal scroll event (two
  fingers sideways, or Shift+wheel) over an overflowing block moves only that block (`ReaderNSTextView.scrollWheel`
  -> `CodeBlockPresenter.scroll`), vertical scrolling is never taken. `CodeBlockInfo.contentWidth` (widest line,
  measured once at build) gives the maximum offset.
- Known limit: selection highlight and click-to-character hit testing use TextKit's unshifted layout, so while a block
  is scrolled sideways a mouse selection inside it lands where the text was laid out, not where it is drawn. Copy code,
  the block menu and select-all are unaffected. The UI pass checks it (handoffs/lead-70.md).

## 2. "Wrap lines": one setting, the existing View > Reader option, also in the block's context menu

- Convention (Xcode, Mail, TextEdit, Terminal): wrapping is a view-level setting, not per object, and a code block
  menu item mirrors it. So the block's context menu "Wrap Lines" (checkmark) and View > Reader > Wrap Code Lines are
  the same switch (`CodeAction.setWrap` -> `ReaderSession.setWrapCode`). It applies to every code block.
- Remembered like the other Reader view options (text size, type style): for the window's session. Persisting those
  options across launches is a separate seam (`ReaderSession.context` is the one place to do it); not done here.
- Wrapping rules (`CodeWrap`, pure, unit tested): a line may break after whitespace (after the first token, so a bare
  indent never breaks) and after a `,` or `;` outside a double-quoted string; never inside a word, a number or a
  quoted token. Whitespace inside a string counts (a long sentence in a string still wraps between words); a comma
  inside a string never does. Continuation lines hang under the line's own indent plus two columns (tab = 4).
- Mechanism: TextKit has no hook to pick break points (the layout manager delegate's `shouldBreakLineBefore` is only
  asked about the breaker's own opportunities and cannot add or force one, verified). So wrapped blocks use
  `byWordWrapping`, and the builder puts an invisible U+200B after each allowed `,`/`;` break the system breaker does
  not know. The rendered text of a wrapped block therefore holds those markers: `CodeBlockInfo.lineStarts` counts
  them, Copy code and "Copy formatted" use text that never had them, and `ReaderNSTextView.writeSelection` strips them
  from a selection copy (plain text only when markers were present). A token wider than the column has no allowed
  break; TextKit then breaks it by character (unavoidable). The system breaker also keeps its standard breaks after a
  hyphen or slash between letters.

## 3. Pretty-print JSON for display

- `CodeJSONFormatter` is a strict RFC 8259 reader over the UTF-8 bytes that writes the document back with 2-space
  indent. Nothing is parsed into values and re-printed: keys keep their order (duplicates stay), strings (escapes
  included) and numbers are copied byte for byte, so `1.50`, `1E+2`, `é` come out as written. It refuses (nil,
  shown as written, silently) anything that is not one object or array: invalid, trailing commas, comments, scalars,
  prose. Bounds: input over 256 KB, or deeper than 128 levels, stays as written.
- Which blocks: language `json`, or untagged when the whole text parses. The formatter also returns token spans for
  the formatted text (keys -> property, strings, numbers, true/false/null -> keyword), because the core's spans
  describe the original text.
- Default view: Formatted, unless the original is already multi-line (the author laid it out), or a claim, finding or
  living reference points into the block (then As written, so line numbers keep pointing at the original lines). The
  session computes the anchored blocks from the overlays (`RenderContext.codeAnchored`, JSON-looking blocks only) and
  rebuilds once when that set changes. An explicit choice always wins (`RenderContext.codeFormat[blockID]`).
- The formatted view shows no line numbers even if the reader picked it while evidence points in.
- UI: on hover, a small As written / Formatted switch sits next to the language label, a "Copy formatted" button
  appears beside the copy button while formatted, and the block menu has Copy Code, Show Formatted/As Written,
  Copy Formatted, Wrap Lines. Copy (button and menu) always copies the text as written. Choices are remembered per
  block for the open document in the session and are cleared when another document opens.
- Cost: it runs inside the render builder (already off the main actor), once per JSON-candidate block, O(size) up to
  256 KB; the result is the same for As written and Formatted, so toggling only rebuilds the document with the other
  choice (no cache needed for v1).

## Seams / things left for later

- Persisting the wrap choice (and per-block choices) across launches.
- Selection while scrolled sideways (see 1); making the window mapping part of hit testing.
- A YAML/XML formatter would be another `isCandidate` + formatter pair feeding `CodeDisplay`.
