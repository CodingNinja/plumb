# m6b-22: the card and the popover draw; the host acts

Context: the evidence card (4.5.9) and the claim popover (5.7.6) share one claim, one action row and one set of words. The session has no intent that presents the Record as refuted sheet (m6b-23), and Open code needs the screen.

Decision:
- `EvidenceCardModel` is built from claims.get (`ClaimDetail`) and holds only decided words and order; `EvidenceCardView` and `ClaimPopoverView` draw it and can be snapshotted without a session.
- `EvidenceCardController` (observable) loads the claim through `session.loadClaim` and answers through `session.apply(_:toClaim:)` and `session.fixPrompt`; after an answer it reloads the claim. A conflict shows the session's sentence and reloads.
- Open code, Record as refuted and the pasteboard are `EvidenceCardHooks` the host supplies. The host maps `recordRefuted(claimID)` to whatever presents m6b-23's sheet; the card records nothing itself.
- Actions come only from the claim's own `actions` mapping and only when the claim has a finding. A refuted claim offers no answers, no fix prompt and no Record entry.
- Single-letter keys (V C H P) are handled with `onKeyPress` on the focusable card and resolved by `EvidenceKey.resolve`, which returns nil while VoiceOver runs or when a modifier is held. Command-E is a normal keyboard shortcut on the Open code button.
- Wire evidence kinds map to the five presentation kinds: file and literal to file, symbol to symbol, commit and verification to commit, document and session to document, anything else (fact, unknown) to anchor.
- WHAT CHANGED uses the facts' was/now lines; when no fact carries lines the first 6 changed hunk lines stand in under the first fact's heading. Glyphs (minus, plus) carry the signal colours; the text stays label.primary mono.
- The AI read is always drawn with `DSHypothesisMark` and a dashed `DSBasisStroke(.hypothesis)`; a prompt version with no digits shows as version 0, never an invented one.

Why: keeps views pure and testable, and keeps writes in one place (the session) as m6b-16 set up.

Revisit if: m6b-23 adds a session intent for presenting the sheet (then `recordRefuted` can call it directly), or a presentation kind for literal and fact evidence is added.
- Section labels use sectionLabel without uppercasing and the claim uses cardTitleSerif italic (lint-tokens forbids ALL-CAPS styling and literal sizes).
