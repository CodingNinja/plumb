# m7a2-05: how the chrome is snapshotted

Context: the sidebar, Scope pill and menu bar panel are driven by models that subscribe to a backend, and the Scope menu is a system `Menu`, which cannot be drawn off screen.

Decision:
- Models are loaded first (FixtureShellBackend for the fixtures-demo states; `MenuBarTestBackend` for scripted states: non-default scope, paused, offline, every menu bar state), stopped, then the view is drawn. The view's own `start()` only restarts subscriptions over the data already held.
- The Scope menu content is drawn by rendering `ScopePill.menuContents` (now internal, was private) in a column: the same sections, rows and titles, without the system popup chrome.
- Each mode is rendered by its own `ShellSnapshot.assert` call with a `Task.yield()` between, so the main actor is not held for a whole four-mode run (lesson 9).
- Repo state dot: M6b has no repo-state atom (SeverityGlyph/FindingDot are severity shapes). `HealthDot` now takes its tint from `ShellRepoHealth(_:).tint` (unknown is neutral, not "ok"), and is a ring for paused/unknown. In the sidebar header the dot sits beside the switcher Menu, not inside its label: a Menu flattens its label colour, which drew the dot black. With Differentiate Without Color the header also shows the state word.
- The Scope picker rows keep a fixed check column so the names align whether or not a row is current.

Why: snapshots found the black header dot and the misaligned picker rows; fixing them changes no behaviour.

Revisit if: M6b adds a repository-state atom (then HealthDot becomes a wrapper of it), or the system menu becomes snapshot-able.
