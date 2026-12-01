# READ FIRST: the 10-minute check ends quietly when nothing changed

Every 10 minutes the watcher asks for a safety check that catches file changes it missed. It used to re-run the whole
index (documents, links, findings, publish), so the app showed "indexing" and "Findings for master are ready" on a
loop. Now (2026-11-29) a **periodic check ends silently, with no indexing shown and nothing re-derived, when all of
these hold**: the last run completed; no snapshot's files or documents changed; snapshot tips and states are the same;
the as-of day has not rolled over; the indexing versions are the same.

- **Time-based findings only change at local midnight** (as-of is snapped to the start of the local day,
  `LocalDayBoundaryAsOf`), so the first check after midnight always runs in full. Nothing else is time-driven.
- Only jobs marked `Periodic` can be skipped. File changes, settings changes, wake, mount and launch always run.
- If a finding looks frozen, or indexing seems not to run, start at `backend/internal/indexer/pipeline/quiet.go`.

# Plumb: how we build (read before any UI, copy, or user-facing behaviour)

## The bar: an Apple Design Award
Investors tie funding to winning one. The full checklist is in design/quality-bar.md. This file holds the
philosophy behind it.

## The person using Plumb can't ask us anything
They have no lead, no spec and no Claude to explain. **If they'd need to ask "what is this?", the design has
failed.** Our main users are likely not technical (design/ideas.user-profiles.md).

Before you ship anything, look at it as that person:
- **Every mark explains itself.** An icon, badge, colour, dot, seal, count or arrow needs one of these:
  - text beside it;
  - a tooltip that says what it means, why it's there and what to do;
  - a VoiceOver label in the same words.

  An icon nobody can name is noise. If you can't write the tooltip in plain words, the mark shouldn't exist.
- **Every state says what's happening:** loading, checking, indexing, offline, empty, failed, partial or done.
  - Say it in a sentence, with the next step where there is one (Try Again, Show Activity, Reconnect Now).
  - Numbers never jump about without a reason shown.
  - Never claim "nothing needs you" while the work isn't finished.
- **Nothing important hides in the spec, a code comment or a commit message.** If a user needs it to understand
  the screen, it's on the screen.
- **Plain words first.** Say "out of date", not "stale finding". Say "copy you're working in", not "worktree".
  Jargon only appears where the profile is developer.
- **Quiet, honest, calm.** Plumb uses no banners or nagging, and doesn't animate for show. Motion explains a change
  and respects Reduce Motion. The app is fast: lists scroll smoothly at 120 Hz, nothing beachballs, and nothing
  blocks the main thread.
- **Do it the way Apple's own apps do,** and follow the HIG. Mail, Finder, Xcode, Safari, Preview and Notes come
  first. When the spec disagrees with the platform, follow the platform and record the difference.
- **The interaction feels inevitable.** Ask "what would someone expect to happen if they clicked this?", then make
  that happen. Every control has a keyboard path and a menu item where Mac apps put one.

## The test before you report READY
Picture a non-technical person meeting the screen cold. For each mark, state and number, ask whether they could
say what it means and what to do next. If the answer is no, the work isn't done, even if it compiles and the
tests pass. Fixing that is part of the task, not polish for later.
