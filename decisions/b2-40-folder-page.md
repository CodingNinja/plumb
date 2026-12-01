# b2-40: folder page, reader jump bar (spec deltas and choices)

Context: design/ideas.directory-links.md §4 and §6.1 (DECIDED), design/ideas.user-profiles.md, b2-38's profile API.

1. **No folder op.** The folder tree is built in the client from one paged `documents.list` (paths), cached per scope
   for 30 s; the README text comes from `documents.source` (added to `ShellBackend`, default `unavailable`); areas from
   `systems.list`. So a folder Plumb knows is a folder that holds a document; folders with only code or assets do
   not appear yet (§6.4's asset gallery and "Generated" pages need a backend listing: later task). Cap 20 000
   documents, then "At least N documents". Not measured on a large repository.
2. **Destination:** `SidebarDestination.folder(path:)` ("" = root). Back/forward, state restoration and ⌘↑ work like
   every destination (`parent` is the enclosing folder). No `plumb://…/folder/` URL yet (§4 URL section): follow-up.
3. **Breadcrumb:** the repository name now always opens the root folder page (it opened Today before), and Today
   shows "repo › Today". A folder page shows every enclosing folder as a segment (Finder's path bar).
4. **Overview** (reader default): title and counts, "What this is" (README's first paragraph quoted with "From
   README.md"; else the README row's summary; else a sentence Plumb writes from the counts, labelled as Plumb's, never
   AI), "Plumb noticed N things here that may be out of date" (sum of `open_findings` of the systems shown) with Show
   Them, Main areas as cards (systems rooted below; at the root only top-level systems; with no systems, the
   subfolders), "About this project/folder" (README preview), then "Browse files" revealing the outline.
   The Briefing op the spec mentions is not used: there is no briefing read in plumb.v1 yet.
5. **Files** (developer default): README preview first (else the generated summary), the contents outline beneath
   (native `List` + `OutlineGroup`: folders first, Finder name order, ↩ / double-click opens, context menu Open, Copy
   Path), facts in the inspector (⌥⌘I; documents, folders, last change, README, Part of, areas). The spec's ⌥⌘0 for
   the inspector is not used: the shell's inspector toggle is ⌥⌘I everywhere.
6. **README preview** is a small block renderer (headings, paragraphs, lists, quotes, code; inline Markdown via
   AttributedString), first 80 blocks, with "Open README.md" for the reader. Raw HTML and badge-image lines are left out.
7. **View choice:** `@SceneStorage("folder.view")` `ProfileChoice<FolderView>` with the profile seal; setting
   `folder.view` registered at launch (ShellScenes.init). View › Show as Overview / Show as Files have no shortcut:
   ⌥⌘1-3 are Documents' View as, ⌘1-9 the sidebar rows.
8. **Systems:** Return / double-click on a system with a folder opens that folder's page (Finder opening a folder); a
   system without a folder still opens its source of truth. Context menu gains Open Folder.
9. **Jump bar:** above the reading column (not over the Thread), 26 pt, hairline below. Segments: repository ›
   folders › document. Folder and repository segments open folder pages in a main window (focusing one that shows it).
   Each segment's small chevron (`chevron.compact.down`) pops an NSMenu of that level's siblings, current checked,
   folders as submenus filled lazily when they open (scale), each with "Open “name”" first; typing selects (NSMenu).
   The repository's chevron lists the repositories. Priorities truncate folders first, then the repository, the
   document last. VoiceOver: "Folder trim" (button, hint "Opens the folder page") and "Folder trim, menu" (menu button).
10. **Keys:** ⌘↑ in the reader opens the enclosing folder page (was disabled). Previous / Next Document in Folder are
   ⌃⌘↑ / ⌃⌘↓ (Go menu; Xcode's previous/next counterpart keys). ⌘↓ stays Go to Successor; ⌥⌘←/→ are the system's
   tab keys. ⌘↑ now beats the text view's "move to beginning of document" in the reader (menu keys win); ⌘↖/Home still
   scroll to the top.
11. **PO bug, reader toolbar:** mode segments are "Reader | Source | Changes" with the full names in the tooltip and
   the segments' VoiceOver labels. **Inspector:** the text tab strip is now Xcode-style SF Symbol tabs (info.circle,
   link, clock, stethoscope, lock) with tooltips and VoiceOver names; fits any inspector width.

Revisit if: a backend folder listing lands (then show code and asset folders, §6.4), or a briefing read lands (then
Overview's summary comes from it).
