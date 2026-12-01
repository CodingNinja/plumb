# pp-12: one Agents page with three lenses

Status: built (compiles; not tested, not rendered: token limit mode). For PO approval: the lens names, the Sessions lens
as a not-built note, and the sidebar row that stays.

## Context
design/product-pages.md section 2 ("Agent Context + Agents: two rows for one job") and lead-139 answer 1 (merge decided,
PO may overrule). Agent Context (b2-12, b2-26) was a real screen; Agents was a scaffold (M7c). pp-03 built the shared lens
bar (`LensHeader`, `CategoryBar`, View > Category ⌃⌥1 to ⌃⌥3) and left the merge to this task.

## Decision
One sidebar row, "Agents". The page has the title "Agents", a count line, three lenses and one sentence under the lenses
saying what the lens shows (the first is the spec's: "When an AI agent works here, this is what it reads.").

| Lens | Shows | Words it replaces |
|---|---|---|
| What they read | The files each AI agent reads for the chosen folder, in order, with size and imports, then the files that need a look | Agent Context's "What each agent loads" and "Problems" sections |
| Rules | Every rule those files give, with Must / Must not / Prefer filter | Agent Context's "Rules" ("Directives") section |
| Sessions | Not built yet: ag-04 (the list of times an agent worked here). The note says so; no sample data | the Agents scaffold |

The names follow the spec (What They Read, Rules, Sessions), not the brief's example ("Instructions", "Context you can
copy"), because the first two are exactly the sections the old screen had. "Context you can copy" is not a lens: it is
the page's one action, **Copy for an AI Agent** (icon beside the lenses, tooltip says what it copies): what each agent
reads and every Must / Must not / Prefer rule, as Markdown (`AgentsBrief`, capped at 60 rules with a line saying how
many were left out). It shows "Copied" with a check for two seconds and VoiceOver says "Copied for an AI agent".
"Copy a starter AGENTS.md" stays in the no-files empty state, unchanged (clipboard only; Plumb writes nothing).

## Old routes and links
`SidebarDestination.agentContext` and `.agents` both stay in Core (saved window state, Go menu, deep links, Today's
instruction-conflict card and the settings start screen keep working). Both land on the page's first lens:

| Old route | Lands on |
|---|---|
| `agentContext` (old row, Go > Agent Context, Today's instruction card, saved state) | Agents, What they read |
| `agents` (old scaffold row, saved state) | Agents, What they read |
| `findings(.agentFiles)` | unchanged: Findings, Agent files lens (the same problems, as findings) |

`.agents` does not open Sessions because that lens is a note until ag-04; when ag-04 lands, point `AgentsLens(route:)`
at `.sessions` for `.agents` only if the row is meant to open Sessions (a sidebar click and a deep link are the same route).
The sidebar highlights Agents for both routes (`SidebarModel.selection`), and the window title is "Agents".
Each route has its own page model, so the lens a person picks stays until the route changes.

## Sidebar
The row is `.agents`; `.agentContext` is dropped from what the sidebar draws (`SidebarModel`). Its badge: the warning glyph
with the count of agent-file findings when any need a look (VoiceOver: "Agents, 3 need a look", the shared HealthWords
phrase); otherwise the green "Live" dot while an agent session is running; otherwise nothing. A count wins over the dot
because a person can act on it; the Sessions lens will show the live session.

## Words
HealthWords: "Problems" became "Needs a look" (section, count, VoiceOver, the tooltip on the row's warning), "No problems in
these files" became "Nothing in these files needs a look". The count line reads "Instruction files for 2 AI agents · 1 needs
a look", "Still reading this repository" while the first read runs, and claims no count while loading or after a failure.
States use StateView: loading, still reading, failure and Try Again, offline, empty, search found nothing (`SearchEmptyView`).
"Agent context" became "What AI agents read" and "Search agent context" became "Search instructions and rules".
The developer profile's terser wording is not done (see handoff).

## Needs from outside scope (asked the lead)
1. `Core/SidebarDestination.swift`: put `.agents` in the Sources section, beside Documents (it is in Activity today).
2. `Lenses/LensDefinition.swift`: `visibleSidebarOrder` should drop `.agentContext`, so ⌘1 to ⌘9 number the rows that show.
   Until then `SidebarModel` hides the row itself, and the ⌘ numbers keep a gap where Agent Context was.
3. The Edit > Copy Agent Context menu item (⇧⌘C) acts on the System page only; the Agents page button has no key yet.
   It needs a `Commands/` change to take the page's copy.
4. The sidebar symbol is still the Agents scaffold's "terminal".

## Revisit if
The PO wants Sessions as the first lens once ag-04 lands, or wants "Instructions" instead of "What they read".
