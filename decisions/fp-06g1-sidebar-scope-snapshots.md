# fp-06g1: sidebar and scope snapshots, reviewed before re-recording

**Context.** The first full run of PlumbShell's Sidebar and Scope suites (fp-06 part 6, audit C1/A45) failed 86 snapshot
references and 9 model expectations. The snapshot policy (decisions/m6b-01-snapshot-policy.md) forbids re-recording to
turn a run green without looking.

**What was done.** Every failing reference was looked at, old beside new, light and dark, and sorted by cause:

| Cause | Kind | References |
| --- | --- | --- |
| Plain register words in the sidebar ("Project areas", "Things to check", "Recent changes", "AI assistants") | intended (user profiles) | every sidebar render |
| One Agents row; Findings' saved filters are lenses, not child rows (pp-03, pp-12) | intended | every sidebar render |
| Health words and shaped health marks beside each repository (pp-01) | intended | sidebar and qa-08 renders |
| The repository switcher is the list's first row (92584b97, PO bug: switcher over the window buttons) | intended | every sidebar render |
| Agents count is the Agents page's "needs a look" (counts.agent_context, 28bdecf5): 7 for telltale, 6 for helm-ios | intended | sidebar renders and SidebarModelTests |
| Short scope pill without repository name or glyphs; menu as single-choice groups; picker with Switch (qa-08) | intended | ScopeSnapshotTests, ScopeModelTests.pill |
| Offline footer copy: "Open Login Items Settings", "General > Login Items" (qa-02) | intended | ConnectionFooterSnapshotTests |
| The picker has a model of its own (qa-08); the test handed it none, so the first mode caught its first search | stale test | ScopeSnapshotTests.pickerSheet |

Those 78 references were deleted and recorded again with `SNAPSHOT_TESTING_RECORD=missing`; each recorded file was then
compared (ImageMagick AE, fuzz 2%) with the render that was reviewed, and all matched except the picker, whose test
changed and whose new renders were looked at on their own.

**Kept as the reference, mismatch recorded as a named known issue (product bugs, not this ticket's to fix):**
1. `SidebarSnapshotTests.nonDefaultScope`: since 92584b97 the 8% accent tint of a non-default scope is a box hugging the
   header's text, inset from the sidebar's edges, with the repository name touching its left edge.
2. `ConnectionFooterSnapshotTests.pane` (pane-long): the unavailable pane's button reads "Try Again" (qa-02) but its
   sentence after a minute still says "Try Reconnect Now, or restart Plumb." (connection.offline.detail.long).
3. `ConnectionFooterSnapshotTests.needsApproval` at the narrowest width: the "Open Login Items Settings" link wraps onto
   two lines centred on each other, so its first line is indented under the text above.

**Picker empty state.** `picker-empty` is replaced by `picker-searching`: a picker with no rows searches as soon as it
appears, so the first thing drawn is "Searching…" with Switch dimmed. The old reference showed a blank list with no
words, which said nothing to a person meeting it cold.

**Not decided here.** In these renders the sidebar header (now a list row) draws the repository name grey in light mode
and without its menu chevron in dark mode. Other rows are grey in the off-screen window too (it is never key), so this
may be the snapshot window, not the app; it needs one look in the running app (handoffs/fp-06g1.md, Follow-ups).

**Revisit if** the header row or the connection copy is fixed: delete the affected references, record them as missing,
look at them, and remove the `withKnownIssue` wrapper.
