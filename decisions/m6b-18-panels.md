# m6b-18: panels decisions

## Context
The freshness popover must show contributions that visibly sum to the score (APP_DESIGN 5.7.4), and the catalog must show every M6b component.

## Decision
- The popover score is never stored: `FreshnessPopoverModel.score` is 100 plus every scored line, clamped to 0...100 and rounded half up (56.6 -> 57, 41.6 -> 42). An engine-reported score is kept only to compare (`agreesWithReportedScore`); the popover always prints the sum.
- AI signals are forced to 0 points in `FreshnessContribution.init`, so they cannot be scored by accident.
- Unknown and Exempt bands show no number (nothing was measured); "Why" is then printed without one.
- The catalog smoke snapshot is light only (the full catalog PNG is 1.7 MB per mode); each panel is snapshotted in all 4 modes.
- Catalog preview values live in `Catalog/DSPreviewValues.swift`; `DSCatalogContent` is the scroll-free body so a snapshot lays out everything at once.
- The AI-unavailable empty state is quiet, factual copy with no error tint; the symbol is the sparkle.

## Why
Agents copy mocks, so the mocks obey the sum and the validity rule; a hidden stored number could drift from its lines.

## Revisit if
The engine sends a score that routinely disagrees with its lines (then ask the engine owner, not the view).
