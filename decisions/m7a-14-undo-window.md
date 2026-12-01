# m7a-14: undo window, grouping and the manager

## Context
`JudgmentResult.undo_until` is documented as "absent when the judgment cannot be undone", but the demo daemon (backend/internal/demo/host/judgments.go) leaves it zero on purpose: unlimited undo within the session (APP_DESIGN 4.5.3). The task says unlimited within the session and expiry after `undo_until`.

## Decision
- Absent `undo_until` = no deadline: the group is registered and no expiry timer runs. If the daemon later refuses the undo (`not_found` or `conflict`), the group is removed and the "can no longer be undone" line shows.
- A present `undo_until` schedules a timer on the injected clock; at expiry the group (its own `UndoEntry` target) is removed from the UndoManager and the notice shows. An undo pressed after the deadline but before the timer ran is refused locally with the same notice.
- One group per `TriageRecord` (one daemon call). A batch over 200 items, or across repositories, is several records and so several groups; `TriageRecord` has no press id to join them (out of scope here).
- The manager's stacks move at the key press; the write follows in order. A failed undo puts the group back on the undo stack (clearing redo); a failed redo drops the group.
- `levelsOfUndo` is set to 0 on the injected manager (unlimited).

## Why
The daemon's own behavior wins over the schema comment; the seam (nil deadline) costs nothing if a real daemon sends deadlines.

## Revisit if
The real daemon uses an absent `undo_until` for "not undoable", or TriageRecord gains a press id.

The choice is one flag: `JudgmentUndoController.absentUndoUntilIsUndoable` (true now). Flip it to false when a real daemon sends deadlines; the schema reading then applies.
