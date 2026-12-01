# lead-50: wire value `unknown` and the design-system enums

**Context.** mp-02 added the wire value `unknown` ("not computed", decisions/mp-02-not-computed.md) to Basis, IntentFamily, AuthorityLabel and Lifecycle. PresentationMappingTests expected every `allKnown` value to map to a same-name DS case, so four tests failed on master.

**Decision.** `unknown` is deliberately NOT a DS case. The mapping in Presentation+Generated.swift (hand-written, not generated) already sends it to the honest neutral from decisions/m6b-01-presentation-enums.md: Basis -> hypothesis (never drawn as fact), IntentFamily -> other, AuthorityLabel -> nil (no badge), Lifecycle -> nil (no pill). The tests now exclude `unknown` from the same-name check and assert each neutral explicitly, and assert `unknown` is still in `allKnown`.

**Why.** The spec (APP_DESIGN.md, AM1) names no UI for an unknown basis, lifecycle, intent or authority, so the existing neutrals stand. Adding DS cases would force a new badge or pill into every exhaustive switch in PlumbDesign, PlumbShell and the components for a state the UI never draws. FreshnessBand and ValidityState keep their own `unknown` case because the spec defines one (Unknown freshness band).

**Revisit if** the product wants "not computed" drawn (for example an em-dash chip); then add the DS case and drop the exclusion.
