# m6b-10: staged pin updates, fades and repaints

**Context.** §5.9: never animate the reading surface during background work; new gutter markers fade in 0.15 s only if off screen, otherwise they appear at the next scroll stop.

**Decision.**
- `ReaderGutter` owns the view's overlays. `show(_:)` applies at once (the reader's own action, a new page, an AI toggle). `stage(_:)` is for background updates: a pin change (added, removed or new state) whose paragraph intersects TextKit's laid-out viewport is held until `applyStagedChanges()`, which the host calls from `onScrollStop`; off-screen changes apply now and new or changed pins fade in over 0.15 s. Overlays without pins (search hits, diffs) always apply at once.
- "On screen" is the viewport range TextKit laid out, which includes a little overdraw: a paragraph just off the edge counts as on screen, so it never pops in while it scrolls into view.
- Pins applied at the scroll stop appear without a fade (the spec reserves the fade for off-screen pins). Under Reduce Motion nothing fades.
- A fragment drawn mid-fade schedules one frame (16 ms) later a repaint of its block; fragments not drawn (off screen) schedule nothing, so an unseen fade costs no work.
- Repaints (fade frames, focus changes) change a draw-nothing rendering attribute (`plumb.gutter.repaint`) over the block, the same mechanism as m6b-05's overlay marker. Layout and the text storage are untouched.
- AI off filters hypothesis claims and hypothesis-basis findings out of the overlays the view gets, so their lens marks go too; deterministic pins are unchanged.

**Why.** The reading surface never changes under the reader's eyes from background work, and a cheap repaint path keeps the 0.15 s fade honest.

**Caveat.** In the offscreen test window TextKit does not redraw on rendering-attribute changes until the next full draw, so tests check that the repaint attribute lands on exactly the right blocks, not the redraw itself.

**Revisit if** the host wants on-screen pins to fade at the scroll stop too, or rendering-attribute repaints prove unreliable in the app.
