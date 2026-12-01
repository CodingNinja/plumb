# m6b-14: math through SwiftMath

Context: APP_DESIGN §10.3 (SwiftMath, baseline aligned, KaTeX fallback only if V12 fails), §5.3.2 (1.05x body, Latin Modern Math).

Decision:
- V12 passed (decisions/verify/V12.md): SwiftMath 1.7.3 is added to PlumbRender (the only Package.swift edit after m6b-01; Package.resolved committed). No KaTeX.
- Block math (`.math` blocks) is an attachment line (MathExtension); inline math is built by the core InlineRenderer as a U+FFFC run with an inline `.math` descriptor, only when a `.math` provider is installed (otherwise today's dimmed source, byte-identical). Lead granted InlineRenderer.swift, RenderTreeBuilder.swift and TextKit/ReaderTextAttachment.swift.
- Baseline: `InlineBaselineProviding.baselineDescent` (Math/) gives the descent; ReaderTextAttachment sets bounds y = -descent for providers that conform. Others keep cap-height centring.
- Size: `DSReaderElement.math` (1.05x body). A display formula wider than the wide measure is scaled down to at most 0.6x, then clipped.
- Colour: reader.text resolved per appearance and reapplied on appearance change.
- Failure: block = TeX in SF Mono in a bg.sunken well with caption "Formula couldn't render: <message>"; inline = TeX in SF Mono, caption as tooltip and VoiceOver label.
- Fixed line height: block lines drop the reader's fixed line height so a tall formula is not clipped. Inline formulas sit in body lines (fixed 25pt at base 15): a very tall inline formula (large fraction in text style) can overlap the neighbouring line.

Why: attachments are the spec's mechanism; a flag on the inline renderer keeps builds without math unchanged.
Revisit if: inline formulas get taller than a line often (then give such paragraphs a flexible line height), or app size matters (14 fonts bundled).
