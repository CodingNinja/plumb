# m7a-11: notification delivery choices

**Context.** The daemon decides what to post (caps, quiet start, level, text; S49). The shell only shows it, once.

**Decision.**
- `NotificationDelivery` marks an id as seen before asking the system, and also marks ones dropped for lack of permission, so a crash or replay never shows one twice and granting later releases no burst. Ids are kept in the injected defaults as id -> `posted_at`, pruned when older than 8 days against the injected clock.
- Categories: one system category per known rule and one more with Open in Editor (`plumb.<rule>.editor`), because a category's actions are fixed; [Open in Editor] shows only when the target has a doc and the repository has a local root. An unknown category value has no registered category and shows plain.
- Interruption: `Interruption` is an open struct enum, so the mapping is `switch` with `.active -> .active` and `default -> .passive`; the local `Level` has no time-sensitive or critical case, so no code path can reach them.
- Routing: the daemon posts `plumb://today` and `plumb://repo/{id}/today[/{item}]`, which m7a-04's `PlumbLink` does not parse; `NotificationRouting` handles those two shapes, then `PlumbLink`, then falls back to the repository's (or All repositories') Today.
- `UserNotificationsSink` is the only file importing UserNotifications; it is compiled but not instantiated in `swift test` (no app bundle). Not run against the real center here: that needs the app (m7a-15).
- Permission offer: first use is stored once in defaults; day 2 is the calendar day after it; only `.notDetermined` offers; accepting asks `[.alert, .sound]`, dismissal is permanent.

**Revisit if** Settings (M7c) adds mute rules (then a third action and an op) or the offer's day count moves.
