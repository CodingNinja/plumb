# m6b-09: signal atoms share one geometry list

Context: the 8pt gutter glyphs (ClaimMarker, FindingDot) must look identical in SwiftUI views and in the NSImages that m6b-10 draws inside a TextKit layout fragment.

Decision:
- Both are described once as `SignalShape` lists (path, fill token, stroke token, width, dash) in `Components/Signals/SignalArt.swift`. `SignalShapesView` (Canvas) and `SignalArt.image` (CoreGraphics inside `appearance.performAsCurrentDrawingAppearance`) draw the same list.
- Existing `DSFreshnessBand`, `DSSeverity`, `DSValidity`, `DSClaimState` (Presentation.swift) are the state types; the atoms extend them (word, spoken label, tone, symbol) instead of adding twins.
- Spoken labels are "State. Number. Reason." from the `Signals` string table; the score is spoken only (VoiceOver), never drawn on the ring.
- ValidityMark AI-suspected: the system `seal` cannot be dashed, so a dashed iris ring (DS.Stroke hypothesis) plus a sparkle surrounds it.
- Images are not cached here; m6b-10 should cache per (state, appearance name, increaseContrast).

Why: one source of truth for geometry; no new state vocabulary next to the generated one.

Revisit if: a glyph needs animation (images are static) or the seal gets a custom dashed symbol.
