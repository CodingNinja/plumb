# fp-24b: project area count

Rule: the Project areas page counts built areas only, the same as the sidebar, and names planned ones after it:
"5 project areas, and 1 planned". Planned areas (no code yet) stay in the list and carry a "Planned" pill.
The page reads `SystemsViewState.shown` (built) and `shownPlanned`. The sidebar count comes from the backend and is unchanged (SidebarModel is fp-24a's).
