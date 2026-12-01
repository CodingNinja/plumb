# m7a-07: sidebar model choices

## Context
SidebarModel/SidebarView (APP_DESIGN 4.4) read repos, repos.summary, index.progress and agents.activity through ShellBackend.

## Decisions
1. **Scope construction is injectable** (`scopeFor`, default `ScopeSelection.scope(repoID:)`, so a default scope carries no name, as the schema says). The demo fixtures export default scopes with `name: "main"`, so tests inject a closure that names it.
2. **The summary subscription follows the window** with `Observations` over (repo, scope); every change cancels and resubscribes, and "All repositories" cancels it and clears the summary. A summary from another repository is cleared at once; within a repository the last counts stay until the new snapshot.
3. **Footer source**: once the first `index.progress` snapshot has arrived it is authoritative (the current repository's run, or the sum of all runs in "All repositories"); before that the summary's `index` stands in. Paused comes from `watching_paused` or `index.activity == paused`. Offline (ConnectionModel not connected) wins over both.
4. **Live marker**: `agents.activity` (all repositories, filtered by repo in the model) once its snapshot arrived, else `counts.agents_live`.
5. **Findings children** (Safe to archive, Conflicts, Agent files) are always shown under Findings with neutral counts; `heldByQuietStart` never appears in the sidebar.
6. **State word**: health decides for Needs you, Drifting, Paused, Lost access; a calm repository says what its index does (Indexing, Out of date, Folder missing, No documents yet) else "All quiet".
7. A failed or ended subscription leaves the last state on screen; the footer's connection line is the only error surface (no per-model error UI in the sidebar).

## Why
Keeps the model a pure reader of plumb.v1 topics, with counts that follow the scope and never animate.

## Revisit if
The daemon adds a repos.summary scripted fixture per scope (drop the injected closure), or M7c adds Add... and the Repository page link to the header.
