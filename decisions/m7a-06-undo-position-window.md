# m7a-06: remembered undo positions expire

Context: a remembered queue position was never cleared, so a later ordinary add could reuse a stale index.
Decision: positions are dropped on replaceQueue and after 30 s (TodayModel.rememberedWindow, measured with the injected PlumbClock, checked lazily). focusOrder excludes ids in `resolving` (they stay in rows for the strike-through).
Why: only an undo should use the position. Within the window the insert is a user action and may move the card the user just acted on; the existing undo test requires it.
Revisit if: undo needs to keep focus stable for the card the user moved to.
