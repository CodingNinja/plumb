# m7a-08: Scope pill choices

Context: the pill is a system `Menu`, which SwiftUI cannot open from code, yet ⇧⌘B must "switch branch, worktree or commit".

Decision:
- `ScopeModel.open()` presents the picker sheet (search field over `scopes.list` query, every branch, worktree and tag), not the menu. The menu's "Pick a commit or tag…" calls the same hook. Esc/Cancel closes it and drops the query.
- `ScopeModel` takes a `fetch` closure (`ScopesListParams` -> `ScopesListResult`) with a convenience init over `ShellBackend`, so paging is testable without a fake backend. The backend adds the page limit (S10).
- Rows: sections are derived from `ScopeKind` (worktrees agent-first, then default branch first with tracked branches, then tags); an empty section is hidden. Later pages append, de-duplicated by `Scope`.
- Pill label shows "working tree ● N uncommitted" only on the main checkout's scopes (default branch, working tree); other scopes show "Repo ▸ name". The dot is inside the translatable string; VoiceOver gets a separate key that says "uncommitted changes".
- "Not yet in main" copy uses docs and conflicts only (findings are for the Timeline panel); all-zero deltas show nothing.
- Scope switching for every scope-aware subscription is `WindowModel.setScope`; models read `WindowModel.scope` (SidebarModel already resubscribes).

Why: keeps the system menu (APP_DESIGN §5.2 chrome) and satisfies the ⇧⌘B hook.
Revisit if: macOS gains programmatic Menu presentation, or the product wants ⇧⌘B to open the menu itself.
