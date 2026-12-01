# ui-01: one place says where you are; nothing draws over the toolbar; every control has words

Context: the PO's Documents screenshot (2026-11-27) showed the breadcrumb and the window title/subtitle stacked and
overlapping, a scrolled card drawn on top of the toolbar, icon-only pills and circles, and a ">>" overflow button.

Decision:
1. The breadcrumb (repository > page, or repository > folders > file) is the one place the toolbar says where you are.
   `.navigationTitle` / `.navigationSubtitle` stay (window, tab, Window menu, Mission Control) but
   `.toolbar(removing: .title)` hides them in the toolbar, as the reader window already does. The title block was also
   what pushed the Scope and Lens buttons into the ">>" overflow.
2. The breadcrumb item has no glass capsule (`sharedBackgroundVisibility(.hidden)`); the current segment is semibold, the
   others are links that get a soft capsule on hover; a path longer than four items folds its middle into a "..." menu.
3. Content never draws over the toolbar: `scrollClipDisabled()` removed from the Documents cards and the Systems gallery
   (it let cards paint outside the scroll view, over the header and toolbar).
4. Every control says what it is. Lens-bar capsules show their name always (not only the selected one). The header
   buttons (Filter, View options, Sort by, Copy for AI) show text beside the icon. The Documents and Systems view
   switchers use words (Cards/List/Folders, Gallery/Map/List) like the Folder and File pages. Tooltips and VoiceOver labels
   stay.

Why: HIG toolbars (title or path, not both), Finder/Mail window chrome; CLAUDE.md "every mark explains itself".

Revisit if: a spec wants the large page title and the breadcrumb merged (the page's own heading still repeats the page
name; it is page content, as in Mail, and ui-03/ui-02 work in that area).
