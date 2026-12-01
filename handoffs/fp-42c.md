# fp-42c: Briefing tab
Done: RepositoryBriefing protocol (Backend/ShellBackend+Briefing.swift), BriefingModel (reloads every 4 s while Plumb is still reading), BriefingView sections (aha card, purpose quote, systems table, strata bars, read first, decisions, active work, thin spots, abandoned, entry points, notes), states (loading, empty, failed, unavailable), strings in RepositoryBriefing.xcstrings, BriefingTab replaces the placeholder. Refresh button (⌥⌘R).
Wiring: one line in Window/Views/ShellWindowRoot.swift passes the backend through an environment value (outside scope, additive).
Not done: paths are not clickable (the briefing gives paths, not document ids); "Show me", "Start reading" and Export belong to fp-42d; no tests (PO 2026-11-30).
