# m7a-10: menu bar model choices

- Glyph aggregation: paused only when every repository is paused (health or state `paused`) and at least one
  exists; else drifting beats needs you beats calm. An empty list is calm. `lost_access` shows in its row only.
- Focused repository: `MenuBarModel.focusedRepoID` is set by the host (the last repository a window showed); it
  falls back to the first row when unset or unknown. `repos.summary` is subscribed for the default scope of that
  repository and replaced when the focus changes.
- Writes: `repos.setWatching` with a new idempotency key per intent (`WriteMetaFactory.newWrite`); the ⏸ toggle
  pauses all, or resumes all when all are paused. A failure is kept in `watchingError` and shown as one line.
- Absent, by the task: Settings button, Search, Add Repository (M7c) and Locate (no op in plumb.v1).
- "Last indexed" uses `RelativeDateTimeFormatter` against the injected clock ("2 minutes ago").
