# m6b-01: presentation enums and how wire values map onto them

**Context.** PlumbDesign components (m6b-08, -09, -17, -18) draw basis, severity, freshness, validity, authority, claim state, intent and lifecycle. PlumbDesign must stay dependency-free (it never imports PlumbClient), and the generated plumb.v1 enums are open RawRepresentable structs, so a newer daemon can send a value this build does not know.

**Decision.** `Tokens/Presentation.swift` defines closed, CaseIterable enums: `DSBasis` (5), `DSSeverity` (5), `DSFreshnessBand` (5), `DSValidity` (5), `DSAuthority` (6 labels + `contested`), `DSClaimState` (7, incl. `refuted`), `DSIntentFamily` (8), `DSLifecycle` (7). PlumbRender's `Core/Presentation+Generated.swift` maps generated values onto them, case by case; tests iterate `allKnown` so a catalogue change that adds a value fails until the mapping handles it. Unknown values map to the honest neutral:
| Wire | Unknown maps to | Why |
| --- | --- | --- |
| Basis | `hypothesis` | the weakest-certainty grammar: an unknown basis is never drawn as fact |
| Severity | `info` | shown, never escalated |
| FreshnessBand, ValidityState | `unknown` | the catalogue's own neutral |
| ClaimStatus | `unsupported` (◌) | nothing established; never supported or refuted |
| IntentFamily | `other` | the catalogue's own catch-all |
| AuthorityLabel, Lifecycle | `nil` | no badge / no pill rather than an authority or state the client cannot name |
`DSAuthority(AuthorityInfo)` gives `contested` when `contested` is true. Living references: `LivingReferenceState` resolved (ok, ok_not_checked_out, ignored_target), broken (missing_file, missing_anchor, missing_symbol, missing_command, renamed, case_mismatch, ambiguous), unchecked (external_unchecked, outside_repo, unknown). For overlays the daemon's `resolved` flag decides.

**Why.** One mapping point keeps wire types out of components and makes the "never claim more than you know" rule (never-break #4, #8) a property of the code, not of each view.

**Revisit if** the catalogue gains its own neutral for basis or claim status, or the product decides renamed/case-mismatch references should draw differently from missing ones.
