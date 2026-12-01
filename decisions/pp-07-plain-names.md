# pp-07: plain names live (2026-11-27)

Status: built, compiles; tests owed (see handoffs/pp-07.md). Source: design/product-pages.md section 3 and build row 15,
design/ideas.user-profiles.md ("Wording follows the profile").

## What changed
The word register (`UserProfile.wordRegister`, b2-38) now drives real strings. A profile still only sets defaults;
nothing is hidden: the developer names, the full path, the branch and the commit stay one hover, one inspector tab or
one Copy command away for everyone.

## The names (reader = plain register, developer = today's names)
| Where | Developer (today) | Reader (plain) | Why |
|---|---|---|---|
| Sidebar, Today | Today | Today | Already plain. |
| Sidebar, Systems | Systems | **Project areas** | A non-technical person says "the parts of the product", not "systems". "Areas" alone is vague; "Project areas" says what and whose. |
| Sidebar, Decisions | Decisions | Decisions | Plain; people look for it by name (product-pages section 8, Q3). |
| Sidebar, Ideas | Ideas | Ideas | Plain. |
| Sidebar, Documents | Documents | Documents | Plain. |
| Sidebar, Agents (the one row; also the old Agent Context page name) | Agents | **AI assistants** | "Agent" means a travel or estate agent to most people; "AI assistants" is the word they use. It is truly AI here, so the label is honest. |
| Page name of Agent Context (Settings, scaffolds) | Agent Context | **What AI assistants read** | Says what the page holds. |
| Sidebar, Timeline | Timeline | **Recent changes** | The page lists what changed, by day. "Timeline" does not say of what. |
| Sidebar, Findings | Findings | **Things to check** | The brief's example. A finding is a thing that may be out of date or wrong, and the action is to check it. |
| Findings view: Safe to archive | Safe to archive | Safe to archive | Plain already. |
| Findings view: Conflicts | Conflicts | **Documents that disagree** | Says what is in conflict. |
| Findings view: Agent files | Agent files | **Instructions for AI assistants** | The files are the instructions AI assistants read. |
| Findings view: Held by quiet start | Held by quiet start | **Held back for now** | "Quiet start" is Plumb's internal term for the first-check hold. |
| Section headers: Knowledge, Sources, Activity | same | same | Plain. |
| Folder pages and file pages | the folder or file name | same | Named for the folder or file in both. |
| Repository's home page | the repository's name | same | Unchanged. |

Collision check: the plain names are all distinct from each other and from the unchanged rows (Today, Decisions, Ideas,
Documents, Safe to archive, Knowledge, Sources, Activity). "Recent changes" does not collide with Documents' own
"Recent" lens (a lens inside a different page). "Things to check" is also used in the plain wording of counts
("3 need a look"): the page and its count read together, not against each other.

Window title, breadcrumb and VoiceOver labels (sidebar rows, the badge and warning labels) all call
`SidebarModel.title(of:)`, so one place decides. A reader hears "Things to check, 12", sees it in the title bar and the
breadcrumb, and the developer hears and sees "Findings".

## Reader: where the document is
The reading page's meta line no longer shows the raw path or the branch for the reader profile:
- Reader: "In the “specs” folder · 3,120 words · 12 min" (a document in the top folder: "At the top of the project").
  The title above it is the document's title, as before.
- Hover (and the VoiceOver hint) on that line: "Full path: docs/specs/a.md · branch main".
- Developer: unchanged ("docs/specs/a.md · main · 3,120 words · 12 min", in mono).
- Banners: "Deleted in a83f21d — showing last version" becomes "Deleted — showing last version" for the reader, with
  "Deleted in commit a83f21d." on hover; "Exists only on feature/x" becomes "Exists only in another version of this
  project", with "Only on the branch “feature/x”." on hover.
- Already in place and kept: the verification stamp ("Verified 13 Nov · a83f21d · by you") is in the header sentence's
  tooltip, never on the page; the inspector's About and History tabs show path and commit ids to everyone.
- "Copy" actions are unchanged and copy the real path or commit.

## How the switch is immediate
- `SidebarModel.register` follows the stored profile through a UserDefaults change observer, so the sidebar, the
  window title and the breadcrumb change the moment Settings changes the profile, in every window, with the sidebar
  shown or hidden.
- `ReaderScreen` reads the same key with `@AppStorage`, so open documents re-word in place.
- Nothing jumps: row heights and positions do not change (names are one line, truncated at the sidebar's width; the
  longest plain names, "Project areas", "Recent changes", "Things to check", fit the 200 pt minimum sidebar width with
  its badge: not measured). The reader meta line is one or two lines in both registers.

## Seam and spec deltas
- PlumbRender cannot import PlumbShell, so the reader reads the profile key itself: `ReaderWording.profileKey` is the one
  definition and `ProfileDefaults.key` is set from it.
- Settings › General's "What this changes" now lists two lines the profile sets: "Names of pages" and "Where a
  document is" (each with its seal), registered by `ProfileRegistry.shared`.
- No spec change to design/APP_DESIGN.md. The sidebar names in APP_DESIGN section 4.4 are the developer register.
- Not done here (outside this task's scope, listed in handoffs/pp-07.md): Go menu items, command palette rows,
  Settings "Open new windows on", page headers inside each screen, the reader window's subtitle (the raw path), and
  the Systems / Findings / Timeline screens' own titles still say the developer names.
