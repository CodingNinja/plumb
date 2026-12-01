### m0-design-appearance-environment · 2026-11-13 · M0 · Accessibility switches go through `dsAppearance`
Context: BUILD_PROMPT §7: reduceMotion, reduceTransparency, colorSchemeContrast and differentiateWithoutColor must be overridable in snapshots and previews.
Decision: PlumbDesign exposes `EnvironmentValues.dsOverrides` (optional overrides) and the resolved `dsAppearance`; `.dsGlass` already uses it.
Why: Defaults to the system setting, so product code needs no special cases.
Revisit if: SwiftUI adds a supported override mechanism.
