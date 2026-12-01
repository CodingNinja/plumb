# m7a-01: Sidebar destinations, shortcuts, symbols and owners

**Context.** APP_DESIGN §4.4 fixes nine rows mapped to ⌘1-⌘9 and Findings' saved filters (Safe to archive, Conflicts, Agent files); §5.6 names a symbol per row and only `archivebox` among the filters. The plan adds a held-by-quiet-start filter (the quiet-start banner's link).

**Decision.**
- `SidebarDestination`: today, systems, decisions, ideas, documents, agentContext, timeline, agents, findings(FindingsFilter?). `rows` is the ⌘1-⌘9 order; `forShortcut(n)` is nil outside 1-9 (⌘0 is never navigation); a saved filter answers 9 and its `parent` is Findings (Up, ⌘↑).
- Symbols: the §5.6 Sidebar names verbatim. Filters: Safe to archive `archivebox` (§5.6); Conflicts `exclamationmark.arrow.triangle.2.circlepath` (§5.6's contradiction finding); Agent files `text.and.command.macwindow` (Agent Context / agent_instructions); Held by quiet start `stethoscope` (Findings). A test checks every name resolves with `NSImage(systemSymbolName:)` on this SDK.
- Sections: Today above all; Knowledge (Systems, Decisions, Ideas), Sources (Documents, Agent Context), Activity (Timeline, Agents, Findings), titles in sentence case.
- `screenMilestone`: Today M7a; Systems, Decisions, Ideas, Documents, Findings M7b; Agent Context, Timeline, Agents M7c (m7a-13's scaffold destinations).
- `WindowRoute` = RepoSelection (.all | .repo(id)) + ScopeSelection (the shell's own enum, so restoration does not depend on wire structs; `scope(repoID:)` and `init?(Scope)` convert) + destination; synthesized Codable.

**Why.** Fixed identities let the sidebar, commands, routing and restoration agree without sharing code paths; lens order and terminology layer on top (m7a-05).

**Revisit if** the design names its own symbols for Conflicts, Agent files or held findings, or a lens needs a row outside these nine.
