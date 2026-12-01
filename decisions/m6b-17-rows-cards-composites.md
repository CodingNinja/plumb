# m6b-17: composites take plain view-data structs; clocks are injected

Context: DocumentRow, KnowledgeCard and FindingCard sit above the m6b-08/09 atoms and must not see wire types (m6b-01).

Decision:
- Inputs are Sendable value structs (`DocumentRowModel`, `KnowledgeCardModel`, `FindingCardModel`) over the DS presentation enums. `FindingCardState` is a DS enum defined here.
- Time is injected as `now: Date` into the row and the finding card (age column "3w", footer "detected 2 h", spoken "3 weeks ago"). Nothing reads the system clock; callers re-render from a TimelineView.
- Spoken sentences use typed arguments and xcstrings plural variations (`age.spoken.* %lld`, `row.a11y.findings %lld %@`), never string concatenation of counts.
- A finding with a `hypothesis` is the AI finding. Zero evidence makes `isRenderable` false; the view renders nothing, and `assertionFailure`s in debug. Tests assert `isRenderable` and never render that case (the assertion would trap).
- Footer actions are optional closures; the more menu lists the same supplied ones, so nothing is shown that the caller cannot perform. Evidence chips call `openEvidence`; without it a chip is inert.
- Collapsed states: intentional, historical, verified and dismissed render as one line; `isExpanded` opens one. "Show n dismissed" is `DismissedFindingsToggle`; the list owner holds the state.
- Selected rows draw with white text on the accent fill and a white-backed glyph tile (the tile tints are unreadable on accent).
- Focus ring: V5 (decisions/verify/V5.md).

Revisit if: PlumbRender needs a different input shape, or iOS needs a different row layout above AX2 (ViewThatFits vertical stack is not built here).
