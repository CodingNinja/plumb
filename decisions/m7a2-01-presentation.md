# m7a2-01: generated -> DS presentation for the shell (reuse PlumbRender's mapping)

**Context.** The Today components (m7a2-02..04) take PlumbDesign's closed presentation enums, never generated plumb.v1 types (open RawRepresentable structs a newer daemon can extend). PlumbRender's `Core/Presentation+Generated.swift` (m6b-01) already maps Basis, Severity, FreshnessBand, ValidityState, AuthorityLabel/AuthorityInfo (+ contested), ClaimStatus, IntentFamily and Lifecycle, and it is `public`.

**Decision.** PlumbShell depends on PlumbKit's `PlumbRender` product and reuses that mapping (one mapping point per wire enum, no copy). `Sources/PlumbShell/Presentation/ShellPresentation.swift` adds only what PlumbRender does not map, each with an exhaustive switch over the catalogue and an honest neutral for unknown values:
| Wire | Maps to | Unknown -> | Why |
| --- | --- | --- | --- |
| FindingState | PlumbDesign `FindingCardState` | `suspected` | weakest claim, drawn in the hypothesis grammar; `suppressed` draws as `dismissed` (muted, collapsed) because the card has no suppressed state |
| Intent | `DS.Symbol.Intent` | `.other` | `generated_reference` and `lfs_pointer` have no symbol of their own either |
| RepoHealth | `ShellRepoHealth` (+ `tint`) | `.unknown` (tertiary dot) | never "All quiet" for a state the client cannot name |
| TodayItemKind | `TodayItemKindPresentation` | `.other` | a plain item with its title and the daemon's actions |
| TodayAction | `TodayActionKind` (+ `wire`, `keycap`) | nil (not offered) | the client cannot carry out an action it does not know |
| ReceiptChange / GateResult / SourceHealth | `ReceiptChangeKind` / `SessionGateOutcome` / `SourceHealthPresentation` | `.other` / `.unknown` / `.unknown` | no addition, deletion, pass, fail or health claim |
| TodayChip | `TodayChipKind` (+ `wire`) | nil (not drawn) | cannot be counted or filtered |
The shell-only enums live in PlumbShell because PlumbKit is M6b's (read-only here) and only the shell draws them. Interruption keeps its existing mapping in `NotificationPresentation.level(_:)` (m7a-11); Today views do not draw it. `keycap` letters are tested against `TriageKeyPress.command`, so the drawn key and the key map cannot drift.

**Why.** Reuse keeps one mapping per wire enum; the closed shell enums keep generated types out of components (Today/ViewData) and make every unknown value a deliberate, tested choice.

**Revisit if** PlumbDesign gains a repo-health or item-kind enum (move the shell enum there), the catalogue adds a FindingState the card cannot show, or PlumbRender's dependency weight on PlumbShell becomes a build-time problem (then move Presentation+Generated to a small PlumbKit target both depend on).
