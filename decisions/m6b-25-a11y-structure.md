# m6b-25: where the reader's accessibility elements live, what the rotors hold

**Context.** The scope is the Accessibility folder only: ReaderNSTextView (m6b-05) and the gutter (m6b-10) are not editable. A test showed that `NSTextView.accessibilityChildren()` does not list subviews, so marker elements added under the text view are never found by VoiceOver.

**Decision.**
- `ReaderAccessibility(reader:gutter:)` installs itself as the reader's `accessibilityRotorProvider` and adds a `ReaderMarkerContainerView` (a group, never hit) to the **reader** after its scroll view. The reader's children are therefore scroll view (text), then the marker group (pins and references): the text-then-pins part of the Tab order. Banner and header are SwiftUI views outside this package folder; `ReaderFocusRegion` records the whole order (banner, header, text, pins) for the screen to follow.
- Rotors: Headings (heading blocks, label = text, else the anchor slug), Claims (claim overlays), Findings (finding overlays and broken references, which draw a FindingDot). Overlay rotors use what the gutter shows (`gutter.shown`), sorted by installed offset, with the AI filter applied again in the model: with AI off hypotheses never appear. A result targets the text view with `targetRange`; a rotor filter matches the label.
- Marker elements: label is the gutter's spoken label (state, reason), plus "AI hypothesis, not verified" for hypothesis basis, plus "n of m". Living references: "link to <path>" or "missing reference: <path>". Elements are stable objects per overlay id. Press = pin activation.
- Differentiate Without Color: the element's title becomes a short text (Supported, Changed, Contradicted, ...) and the label starts with it. Drawing the words in the gutter is not done here (see handoff Needs).
- ⌘L / ⇧⌘L: `ReaderAccessibility.nextPin()/previousPin()` call the gutter and post `focusedUIElementChanged` on the marker element.

**Why.** Keeps every change inside the scope while giving VoiceOver real elements; the model is pure so order and labels are tested without a window.

**Revisit if** ReaderNSTextView gains an `accessibilityChildren` override (then move the group under it), or the gutter owns focus changes itself (then drop `nextPin`/`previousPin`).
