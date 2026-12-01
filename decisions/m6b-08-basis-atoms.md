### m6b-08-basis-atoms · 2026-11-25 · M6b · Basis atoms: API shape and three choices

**Context.** The certainty grammar atoms (BasisMark, HypothesisMark, Why? popover, GlyphTile, Pill, AuthorityBadge, IntentLabel) take only DS presentation enums.

**Decision.**
1. Pill dashed/dotted outlines are drawn from `DS.Stroke.style(for:)` (`DSOutlineKind`: dashed = hypothesis style 3/2, dotted = inferred style 1/2.5), so no `StrokeStyle(dash:)` appears here and the designlint stroke-dash rule holds. The outline uses a near-capsule `RoundedRectangle` (radius half the height minus 0.5pt), because an exact capsule or half-height radius left flat notches on the solid stroke in the rasterised snapshots.
2. The hypothesis tooltip date is formatted ISO `yyyy-MM-dd` (UTC), locale independent, so tooltips and snapshots never depend on the machine; the sentence itself is a catalog format string with typed arguments (`%@ %lld %@`).
3. `.dsWhy` opens on a 450 ms hover dwell or on ⌥-click, and is also an accessibility action; AuthorityBadge enables it only when a `reason` is given, and the same reason is appended to its VoiceOver label.

**Why.** Keeps the grammar in one place, keeps snapshots stable, avoids popovers flashing as the pointer passes.

**Revisit if.** The spec fixes a hover delay, or the notch no longer appears on a newer SDK.
