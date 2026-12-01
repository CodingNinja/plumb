# m6b-23: Verify and Record as refuted sheet content

## Context
APP_DESIGN 4.5.9 specifies both sheets; m6b-27 owns the `.sheet` presentation, the ⇧⌘V shortcut and the haptic. m6b-16 owns the intents.

## Decision
- Content views take a `ReaderSession` (or a preloaded model) and an `onClose(ReaderSheetOutcome)` closure; `.confirmed` is what m6b-27 hooks the haptic and dismissal to. State lives in `VerifySheetModel` / `RefuteSheetModel` (observable), so logic is tested without a view.
- Tier is drawn as a BasisMark: direct = observed, structural = inferred, semantic = hypothesis. The tiers are deterministic, heuristic and interpretive in that order, which is what the basis grammar means; the word (and "optional") is shown next to the mark.
- The uncommitted-changes warning uses our catalog sentence (no count, to avoid a plural rule); the paths follow in code type. Warning kinds this build does not know show the daemon's deterministic `text`.
- Errors show `error.message` plus the daemon's message key in small type. A `conflict` on verify (head moved) re-reads the proposal and keeps the sentence, so the next confirm names the new head.
- Confirm is the sheet's one `.dsProminent` button (Return); Cancel answers Escape. Confirm is disabled while loading, while sending, and (refute) until the reason has non-blank text.

## Why
Keeps the sheets presentation-agnostic and the writes in the session's plumbd intents only (BUILD_PROMPT 3 #5, #10).

## Revisit if
The spec gives a tier-to-basis mapping, or the chrome wants the sheet to own its dismissal.
