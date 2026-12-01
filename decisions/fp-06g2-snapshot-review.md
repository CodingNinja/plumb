# fp-06g2: menu bar, window, activity and add-repository snapshot review (2026-11-28)

Policy followed: decisions/m6b-01-snapshot-policy.md (delete the reference, record it with
SNAPSHOT_TESTING_RECORD=missing, list it here). Every mismatch was diffed pixel by pixel and looked at before and
after; nothing was re-recorded blind.

## Re-recorded, with the cause

| Reference(s) | Cause | Verdict |
|---|---|---|
| IndexActivitySnapshotTests, 13 light references: checking.inline-checking, runningKnownTotal.inline-known, runningStillWorking.inline-still-working, longStrings.inline-long, logIndexing.log-indexing, logIndexing.log-still-working, logScrolled.log-long, idle.idle, idle.not-indexed, problems.stopped, problems.paused, problems.offline, several.several | qa-05 (DS-13) darkened `label.tertiary` in light mode from 6E6E76 to 62626A for contrast (decisions/qa-05-type-and-colour.md). Only tertiary pixels moved (log timestamps, waiting-stage circles, "Not connected" line): 0.07-1.9 % of pixels, max channel delta 12-21, new pixels darker. Dark references unchanged and still pass. | Intended. Re-recorded. |
| IndexActivitySnapshotTests inSidebar.sidebar-inline (light, dark) | The real sidebar above the activity block changed: plain names (pp-07/pp-18: Systems -> Project areas, Agent Context -> AI assistants, Findings -> Things to check), Findings' saved filters moved into the lens bar (pp-03), Recent changes row, repository switcher as the first row (92584b97). The activity block itself is unchanged. | Intended. Re-recorded. |
| MenuBarSnapshotTests empty.empty (4 modes) | Test change, not a product change: the snapshot built the panel without `addRepository`, so it showed a disabled "Add a repository..." button. The app always passes `AddRepositoryCoordinator.shared.action` (MenuBarScene, MainWindowScenes), so a user never sees that. The test now passes an action, as the app does. | Re-recorded with the live button. |

## Reviewed and kept (they pass)

MenuBar panels (calm, needs you, drifting, checking, offline, paused, lost access, the two differentiate-without-colour
variants) and the four glyph states; Onboarding (welcome with and without the flow, Login Items, could not start,
stopped, updated notice); Add Repository (adding, not a repository, no access, not running, cannot add). Each was
looked at in light mode against CLAUDE.md's test; the bugs found are listed in handoffs/fp-06g2.md, not re-recorded
around.

Render notes (not bugs): the "Watching" switch and default buttons draw in the inactive-window style off screen (the
switch knob is still on the right when watching, left when paused); Add Repository titles are serif by design
(`Font.ds.headline` is `.system(size: 20, design: .serif)`).
