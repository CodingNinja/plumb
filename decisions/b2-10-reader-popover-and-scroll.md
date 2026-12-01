# b2-10: claim popover, scroll position, table pins, definition cells, not-checked marker

**Context.** PO on a real long doc with tables: "this page doesn't scroll right"; the claim card opened inline under a table
row. b2-09 left five items.

**1. Popover placement (HIG, Popovers).** A pin now opens an `NSPopover` (`ReaderTextView.showPopover`, new file
`TextKit/ReaderTextView+Popover.swift`), content `ClaimPopoverHost` (360 wide, the designed claim popover), anchored to the
pin's rect (`ReaderGutter.pinRect(of:)`). Behaviour: transient (closes on a click elsewhere or Escape), one at a time,
arrow at the pin, preferred edge = the pin's leading side (the margin, so it does not cover the text the pin belongs to;
`popoverEdge` flips to the text side only when the screen has no room), animation off under Reduce Motion, size follows the
content (`sizingOptions = .preferredContentSize`: a card that finished loading grows without moving anything). It follows
its pin on scroll stop, refresh and resize, and closes when the pin scrolls out of view or its document changes.
Convention: a transient popover closes on the mouse-down of the click that then asks for it again (the pin), so a request
within 250 ms of a user close is the same click and closes it for good (toggle). The inline card
(`insertAccessory`, EvidenceCardView) is no longer used by the app; the API stays for the snapshot tests.

**2. Why the scroll position jumped (found by test, not guessed).** The inline card made room by raising the block's last
paragraph spacing (an edit of the text storage, plus again whenever the card changed height: loading line to full card).
TextKit 2 keeps the clip view's y and re-lays out the viewport: fragments below the edit take their new positions only when
the viewport is laid out, so anything on screen below a card opened above it moved by the card's height (reproduced in
`ReaderPopoverTests.aHeightChangeAboveTheViewport...`: the page moved 314 pt for a 300 pt card without the anchor fix). Table rows are a single
attachment paragraph, so a card for a table block opened right under the table and pushed the rest of the page. Fix: the
popover changes no layout at all (tested: text, scroll origin, fragment positions and page height identical before, during and
after). `keepingScrollPosition` also puts the anchor fragment back for any remaining paragraph-style edit (the legacy card).

**3. Wide tables overhang the gutter (contained fix).** A block attachment's view is centred on the column up to the wide
measure, so it always covers the column's 28 pt gutter. Its pins now stand in a gutter just left of the table's own left edge
(`ReaderLayoutFragment.gutterShift` = `wideOverhang`; the wide measure always leaves at least the 32 pt side padding free
there, so it stays inside the view). Hit-testing, cursor rects, the accessibility frame and drawing all read the fragment's
gutter. Spec delta for the PO: pins of tables/diagrams/images are not in the text column's gutter but beside the block.
Not changed: a table narrower than the column is still left-aligned at the wide measure's left edge (140 pt left of the text
at wide windows); centring or column-aligning short tables is a design call, listed in the handoff.

**4. Definition cells.** `claims/definition.go`: a table-cell sentence is not a claim when it has at least 4 words, no verb
or modal (short list, errs towards keeping the claim) and no code span. "Schemes for carrying messages longer than 8 bytes
across several frames" is no claim; "8 bytes", "The payload is at most 8 bytes", a cell with a code span, and the same words
in a paragraph stay claims. The text block carries no column or row, so a real "term column + description column" rule needs
the table's column index in `doc.TextBlock` (parse/build.go, outside scope): follow-up for the lead.

**5. Not-checked marker.** `DSClaimState.aiUnchecked` keeps its name (wire value). Its marker is no longer the iris sparkle:
it is `questionmark.circle` drawn at 8 pt (a solid tertiary ring with a question mark and dot). HIG: a question mark means
"unknown"; `circle.dashed` was rejected because the unsupported marker is already a dashed ring and `DSFreshnessBand.unknown`
uses it. The Claims lens colours the underline neutral (label.tertiary, still dashed) instead of iris. The drawn art is
shared by the SwiftUI view and the TextKit image, so both change.

**Why.** Never label non-AI output as AI; a popover never moves the page (HIG).

**Revisit if** the protocol gets a `not_checked` status (rename the enum); the popover's side feels wrong on small windows
(measured only in tests, not in the running app).
