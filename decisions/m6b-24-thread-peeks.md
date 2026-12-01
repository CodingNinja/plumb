# m6b-24: the Thread pane and hover peeks

## Context
APP_DESIGN 4.5.9 puts the implementation for the current section in a right pane (the Thread) and shows peeks on hover over living references. The text view, the session and the screen belong to other tasks; this one may only add files under `Reader/Thread`.

## Decisions
1. **The Thread is a model plus a view, wired to the text through a two-closure target.** `ThreadModel` follows the reading position (debounced 300 ms; it only does anything when the nearest heading changes), reads `session.panels.implementation(anchor:)` page by page, and holds the selection. It talks to the text through `ThreadTextTarget { setHits, scrollTo }`; `ThreadTextTarget(textView:session:)` (macOS) builds it from a `ReaderTextView`. Nothing in the text storage changes, so nothing reflows.
2. **Highlights are search-hit overlays on the blocks the daemon named** (`ImplementationItem.blockIds`), in text order, with the current one marked `current: true`. Paragraph-level, not word-level: the daemon says which paragraphs discuss the symbol, and guessing word offsets from the symbol name would invent a second source of truth. Blocks of a page not installed yet are counted (`unloaded`) and the row says so.
3. **A tier is shown as its basis** (direct observed, structural inferred, semantic hypothesis; APP_DESIGN 4.1.1) with `DSBasisMark`, the same mapping the Links tab uses (`RelationshipTier.presentationBasis`).
4. **The mini-diff folds the changed hunks into the current lines** (`ThreadPeekLines`): added lines marked with a plus, removed lines struck above the line that replaced them with a minus, the window opening one line above the first change. Marks carry the meaning, washes only reinforce. With no current lines (a deleted file) the hunks themselves are drawn.
5. **Hover finds the reference through the RenderDocument, not the text storage.** `plumb.linkTarget` is not an NSAttributedString attribute (the key is not ObjC-convertible), so `PeekHit.at(renderedOffset:in:)` reads the block's runs. Resolved references only: code (path, symbol, line), internal document (card via documents.get), footnote (`[^label]` link target with the definition block as its anchor). Broken, external and image links get no peek.
6. **The popover is an `NSPopover` after 500 ms** (`ReaderHoverPeekController.standardDelay`), cancelled when the pointer leaves the reference, shown over the text without touching it. It is static and not interactive; leaving the reference closes it.
7. **The doc card has no AI summary**: documents.get carries none, so the card shows the observed freshness reason as its sentence and never a hypothesis mark.
8. **Files not in the card's scope stay untouched.** The text view keeps owning `setOverlays`; the screen must merge `ThreadModel.highlight.overlays` into the set it gives the view (see the handoff, Needs).

## Why
Block-level hits and a closure target keep the Thread free of text-view internals and let the same model serve macOS now and iOS (M10) later. Resolving hovers through the document avoids depending on attribute bridging that does not exist.

## Revisit if
- plumbd adds per-mention source ranges to documents.implementation: highlight the mention, not the paragraph.
- A user wants to move the pointer into a peek (copy a line): switch the popover to `.transient` and keep it open while the pointer is over it.
