# m7a-13: the window is sidebar + one detail pane until a screen needs a list column

Context: APP_DESIGN 4.2 gives NavigationSplitView(sidebar, content, detail), with the content column collapsing for
single-object screens. Every destination built in M7a (Today and the scaffolds) is a single page.

Decision: `ShellWindowRoot` uses the two-column NavigationSplitView (sidebar, detail). `WindowDestinationKind.usesListColumn`
is the switch; a screen with a list (M7b Systems, Documents, Findings) adds the middle column when it lands.
The inspector toggle and `.inspector` stay closed while `providesInspector` is false for every kind.
Scaffold counts come from the sidebar's own `SidebarRow.accessory`, so a count can never differ from the sidebar's.
Timeline and Agents have no count in `repos.summary` (Agents only a live flag), so they show no count sentence.
The offline sentence fills the detail only until a first session has opened; after that the models keep their data and
the sidebar footer says the connection is down.

Revisit if: a destination in M7b needs a list beside its detail.
