# m7a2-03: Today card, what it reads and what it leaves out

## Context
`TodayCardData` (m7a2-01) carries the claim, evidence, AI line, suggestion, peeks, phone request and actions, but not the
actor, a second document, a new document's classification or a proposal's rationale. Those live on the wire item
(`actor`) or nowhere (the pair of a duplicate, the classification). ViewData is m7a2-01's scope.

## Decision
- `TodayCard(data, extras:, now:, perform:, openEvidence:)` reads `TodayCardData` plus `TodayCardExtras` (actor name,
  branch, pair document, classification, rationale, optional typed chips). `TodayCardExtras(item:branch:)` fills what the
  wire item has (actor, receipt branch, a proposal's first attested line as rationale); the screen supplies the rest
  when the daemon starts sending it. No field is invented: absent extras draw nothing.
- Layer-1 buttons are the offered actions except H, S and P (they work from any layer, no button, spec 4.5.3).
  "Intentional…" uses the card's own title (the Triage catalog says "Intentional exception"). Keycaps and the hint
  line `? Why · ␣ Peek · P fix` show only while `showsKeycaps` (the focused card).
- The wire gives evidence sentences, not typed references. Chips come from the two unambiguous shapes in a sentence
  (a commit id: 7-40 lowercase hex with a digit and a letter; a path with a known extension), else, for a finding card
  with evidence lines but no reference, the subject document. `extras.chipsOverride` replaces this when typed
  references exist.
- A finding's layer-2 body is `FindingCard` (no footer actions: C V E X are the buttons). It is skipped, and the AI claim
  hidden, when `FindingCardModel.isRenderable` is false (AI finding with zero chips): FindingCard asserts in debug.
- A proposal shows actor, "Agent says" rationale and the subject; Apply / Copy patch / Reject / Defer are absent
  (proposal operations arrive in M8). Whatever the daemon offers (Done, Snooze) is drawn.
- `ai_pending` draws the static line "Thinking…" (circle.dotted, no shimmer) in the AI slot, only while hypotheses are
  visible (the view data already gates it).
- Snapshots: every kind x layer in 4 modes (30 cases, one test case each so no test holds the main actor long), plus
  unfocused, AI-off/hypotheses-hidden (new document, finding, a pending item), Thinking and four peeks.

## Why
Seam first: the card takes plain values and closures, never a model or a wire type, so the iOS card (M7b) can reuse
the parts. Nothing is invented for fields the daemon does not send.

## Revisit if
The daemon adds typed evidence references, a second document or a classification to TodayItem: fill `TodayCardExtras`
from them in the screen and drop the sentence reading.
