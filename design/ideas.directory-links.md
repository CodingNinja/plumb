# Idea: directory links and folder pages

Status: concept (PO 2026-11-27). Not an implementation plan. The PO's words: "a lot of times we link to a file,
where linking to the directory (in the reader) may be a better idea … generate a nice 'index' UI for things like a
system … maybe we link to the dir rather than the file if it's contextually relevant."

## 1. What the PO is really asking for

The reader has two zoom levels today: one file, or a whole named system. Most of the time people think in a level
between them, an area of the code ("the trim folder", "the backend's store"), and a folder is the repository's own
name for that area. When a link only ever lands on one file, it answers "open this" when the person was asking
"show me this part" or "where am I". So the need is not mainly a link-rewriting rule. It is a place in the reader
for an area: a page you can land on, read top to bottom, move up and down from, and link to. Once that place
exists, links can point at the right level, and the hard part is deciding the level without surprising anyone.

## 2. Where it shows up today

- **Documents that name a folder.** "The controller lives in `src/trim/`" or `[the store](../backend/store/)`.
  The link engine resolves a directory as `ok` (§10.5) but there is nowhere to go: the link either does nothing or
  opens Finder, and Finder shows file names with no meaning.
- **Documents that list files.** A plan or architecture doc lists 12 files, 11 of them in one folder. The reader
  shows 12 living references. The author meant "this folder, and here are its parts".
- **System page, Code section (§4.5.5).** It lists the top files and an entry point. The header already says
  `src/trim/`, but that path isn't a destination. "8 source files" can't be opened as a set.
- **Findings evidence.** A coverage finding ("this area has no docs") or a drift finding over many files points
  at one file, or at a system that may not exist for a plain folder.
- **The Thread pane (⌃⌘J).** Ranked files for a section. When most of them share a folder, the ranking reads as
  noise; the real answer is "this section is about `src/trim/`".
- **Agent capsules and get_context.** Agents already ask with `paths` (§10.16), and the paths are usually
  folders. Humans have no matching view of what an agent gets for a folder.
- **Reader header.** The path `docs/engine/TRIM_CONTROL.md` is plain text. There is no "go up" to the folder that
  holds this document and its siblings (the spec mentions a Reader breadcrumb for Alignment only).
- **Documents › Group by Folder (§4.5.8).** Folders are already a grouping, but a group heading is not a page.

## 3. Design options

**A. Folder browser (Finder inside Plumb).** A tree or column view of the repository with Plumb badges (doc
counts, freshness dots). Familiar and cheap. But it duplicates Finder and Xcode, shows structure without meaning,
and doesn't answer "what is this area?". It's a navigator, not a destination.

**B. GitHub-style folder page.** The folder's listing, with its README rendered below. Users know it from GitHub.
It works well when a README exists and falls flat when one doesn't (most agent-written repos). It ignores what
Plumb knows that GitHub doesn't: the docs elsewhere that describe this folder, decisions, findings, freshness.

**C. Every folder is a system.** Treat any folder as a lightweight system and reuse the System page. One screen,
no duplication. But it dilutes "system", which is a judged unit with a source of truth, a name and a capsule;
`vendor/` or `tests/fixtures/` would gain a System page full of empty sections.

**D. One area page, two depths (recommended).** A single page type for "a place in the repository". A folder that
is a system root shows the System page with a folder strip added; any other folder shows the same page built from
the same sections, with only those that have something to say. Systems stay named and judged; folders become
places. One component, one route shape, no near-duplicate screen.

Trade-offs in one line each: A is cheapest and least useful; B is familiar but thin without a README; C is one
screen but muddles the model; D costs a little design work up front to share sections, and pays back on every
surface that needs "show me this area".

## 4. Recommendation

### The concept: a folder is a place

Any folder in the indexed tree can be opened in the reader like a document: it has a URL, it sits in back and
forward history, it opens in a tab with ⌘-click, it can be bookmarked, dragged out and shared with ⌘C. The page
explains the folder first and lists it second. If the folder is (or is the root of) a system, the page is that
system's page; the header says so and the listing appears as a section. A system spanning several roots keeps its
System page; each root's folder page says "Part of Engine Trim ›".

### The folder page

```
┌────────────────────────────────────────────────────────────────────────────────────────────────────┐
│ telltale › src › trim                                               Part of Engine Trim ›          │
│ trim                                                                                              │
│ 8 source files · 2 folders · described by 12 documents · last code change 2 d                      │
│ [Copy Agent Context ⇧⌘C]  [Show in Finder]  [Alignment ⌃⌘A]                                        │
├───────────────────────────────────────────────────────┬────────────────────────────────────────────┤
│ ABOUT THIS FOLDER                                     │ CONTENTS                         List ▾    │
│ "Controls engine trim positioning and exposes trim    │  ▸ calibration/       2 files   ◌ no docs  │
│  state to the helm interface." — README.md ●          │  ▸ tests/             5 files              │
│                                                       │    README.md          ● doc                │
│ DOCUMENTS ABOUT IT                                    │    trim_controller.cpp   Entry  ◐ drifting │
│  ⌂ TRIM_CONTROL.md  Source of truth ✓  docs/engine/   │    trim_broadcast.cpp                      │
│    CAN_PROTOCOL.md  §3.2 · docs/protocol/             │    …  6 more                               │
│    TRIM_PLAN.md     Plan · 1 open                     │                                            │
│                                                       │ RECENT ▁▂▅▂▁▁▇                             │
│ DECISIONS THAT APPLY                                  │  Thu trim_broadcast.cpp · rate configurable│
│  ◆ Poll at 10 Hz (not events)          Accepted       │  Tue 3 docs touched by Claude Code         │
│                                                       │                                            │
│ FINDINGS HERE 2                                       │ AGENT INSTRUCTIONS IN SCOPE                │
│  ◐ "broadcasts at 10 Hz": code changed          ›     │  src/trim/CLAUDE.md · 4 rules              │
│  ◌ calibration/ has no documentation            ›     │                                            │
└───────────────────────────────────────────────────────┴────────────────────────────────────────────┘
```

- **About this folder:** the folder's own README first paragraph, quoted (●); else the source of truth's first
  paragraph; else an honest line ("No document describes this folder yet") which is itself a coverage finding. AI
  summary only when AI is on, footnoted, as on the System page.
- **Documents about it** are the ones that link to, mention or are locked against paths inside it, wherever they
  live, ranked by authority. This is the part GitHub can't show and the reason the page is worth having.
- **Contents** is a native outline (disclosure rows, like Finder's list view), folders first, each row with its
  Plumb meaning: doc, entry point, freshness, "no docs". Space is Quick Look, ↩ opens, ⌘E opens in the editor.
- Sections with nothing are omitted (System page rule). A folder of assets shows Contents and little else, and
  that's fine.
- **Arriving from a file:** when you reach a folder from a file (the breadcrumb, a grouped list, a finding), the
  page opens with that file selected in Contents, so "go up" never loses your place. This is Finder's "Show in
  Enclosing Folder" (⌘↑); the spec's Go › Up (⌘↑, paragraph → doc → system) gains the folder step:
  paragraph → doc → folder → system.

### When links go to folders and when to files

The rule of thumb: **never replace what the author wrote; add the folder level beside it.**

1. **The author named a folder** (a link or path ending in a folder): it goes to the folder page. No guessing.
2. **The author named a file:** it goes to the file, always. The reader header gets a breadcrumb (`src › trim ›
   trim_controller.cpp`) whose segments are folder pages, so the folder is one click away and never in the way.
3. **A list concentrated in one folder** (a doc's bullet list, the System page Code section, Thread pane ranks,
   finding evidence): when most items share a folder (start with at least 4 items and about 80-90% in one folder;
   tune on real repos), show one grouped row, "`src/trim/` · 11 files ›", that opens the folder page, with a
   disclosure to show the files inline. In the reader this is a margin affordance next to the list, not a rewrite
   of the list. The outliers stay as their own rows.
4. **Surfaces about areas** (coverage, ownership, "no docs here", system roots, capsule scope) point at folders
   by default, because the subject is the area, not a file.
5. **Hover tells you where you're going.** A folder link's hover peek is the folder card (purpose line, counts,
   freshness); a file's peek stays the code peek. ⌘-click opens either in a new tab, ⌥-click shows in Finder.

This keeps cleverness visible and optional: grouping is a presentation the person can expand, never a hidden
redirect.

### URL and navigation

Add `plumb://repo/{repoID}/folder/{path}` (with the existing `@{commit}` and `?snapshot=` options), and
`?select={file}` for "folder with this file highlighted". The repository root is the folder page for `""`, which
can grow into the repository's own front page. Back/forward, tabs, state restoration and Handoff treat folders
exactly like documents.

## 5. How it connects

- **Systems:** a system root's folder page is the System page (same sections, same Copy Agent Context). Folders
  give systems a way to be explored below their root and give unsystemed folders a page without becoming systems.
  "Why is this a system?" can point at the folder that produced it.
- **Documents:** Group by Folder headings become links to folder pages; the reader breadcrumb makes every
  document's neighbourhood reachable; a README is shown as the folder's voice, not as a lonely file.
- **Thread pane:** when a section's implementation is concentrated, the pane leads with the folder row ("This
  section is about `src/trim/`") and then the ranked files.
- **Capsules and get_context:** `get_context(paths: ["src/trim/"])` already resolves paths to owning systems.
  The folder page's Copy Agent Context gives humans exactly what an agent gets for that folder, so "context for
  this folder" means the same thing on both sides. For folders under no system it is a smaller capsule (docs
  about it, decisions in scope, instructions in scope, known non-facts).
- **New knowledge for free:** once folders are objects, coverage ("12 folders with code and no docs"), drift per
  folder, and later ownership become natural folder-level facts, and the Coverage treemap can drill into folders.

## 6. PO answers (2026-11-27)

**When:** build this once every running batch-2 agent has landed, master is merged and the tests run clean.
**Bar:** decide each point by what end users would love, aiming for the Mac app design award.

1. **Is the repository's root folder its home page?** DECIDED (PO 2026-11-27): yes, one page, shown two ways by
   the person's profile (design/ideas.user-profiles.md; this page is the first place profiles apply):
   - **Overview** (default for "I'm not technical"): a plain-language summary from the Briefing (what this is,
     what's going on, what may be out of date), the main areas (systems) as cards, then "About this project" (the
     README in the reader). Files sit behind "Browse files".
   - **Files** (default for "I'm a developer"): the README first, the folder's contents as an outline beneath it,
     and the Briefing in the inspector (⌥⌘0).
   - Either person can switch at any time (View › Show as Overview / Files, and a segmented control in the
     toolbar). The choice sticks per window, like Finder's view options. Every folder page works the same way
     (overview of that area, or its README and files). Double-clicking a folder-based system opens its folder page.
   The earlier discussion follows.
   - **What it means:** every folder gets a page, so the repository's top folder gets one too (its README, its
     top-level folders, the docs that describe the whole repo). The spec already has a different "front door" for
     a repository, the Repository page with its Briefing (APP_DESIGN §4.5.2, §4.5.23): what the project is, what to
     read first, how healthy its docs are. So when you click the repository's name (in the breadcrumb, the sidebar
     or ⌘↑ from a top-level doc), do you get the plain root folder page, or the Briefing?
   - **Lead's recommendation:** one page, not two. Clicking the repository's name opens the Repository page, and
     its top half is the root folder (README first, then the top-level folders as a browsable outline, like
     GitHub's repo home, which everyone already knows). The Briefing ("What this is", "Read these first", "Needs
     attention") sits beside it or under it. Users get the familiar thing (the README and the tree) and the thing
     only Plumb can tell them, in one place, with no "which page am I on".
   - **Status:** awaiting the PO's yes/no.
2. **Which docs count as "about" a folder?** (Decided by the lead, on what users would love.) Be complete but
   honest. Include:
   - docs that link into the folder
   - docs that live in it
   - docs named after it by convention (`docs/<folder>.md`, `design/<folder>*`, a README one level up that has a
     section for it)

   Each shows how it was found, as a small plain label ("Links here", "Lives here", "Named after this folder"),
   so nothing feels like magic and a wrong guess is easy to spot. Order them by trust (source of truth first),
   then by freshness. Someone opening a folder wants everything written about it, not only what was linked
   perfectly.
3. **Does grouping apply inside rendered documents?** (Decided.) Never change what the author wrote. The rendered
   list stays exactly as written. When most items in a list sit in one folder, a quiet margin affordance (like the
   reader's existing pins) offers "All in src/engine/trim/ · Open folder", and hovering a file link shows its
   folder in the preview. Plumb's own screens (System page, Implementation pane, findings evidence, capsules)
   group by default as "folder · N files" rows that expand. Readers trust a reader that never rewrites the
   document; the shortcut is there when they want it.
4. **Do folders with no docs or code get a page?** (Decided.) Yes, and each kind gets a page that suits it:
   - an assets folder shows a gallery with Quick Look (space) and sizes
   - a generated or third-party folder (`vendor/`, build output, lockfile trees) shows a calm label ("Generated
     by …" or "Third-party code"), its size and its contents, with no findings and no coverage nag
   - an empty folder says so in one line

   None of these count against coverage. Every folder you can click should feel deliberate, never a dead end.
5. **Folder page and System page for the same folder?** (Decided.) One page. The System page shows a slim folder
   strip (path breadcrumb, file count, "Show contents" outline), and the plain folder page shows a "Part of
   <System>" link when its folder belongs to a system but isn't its root. One place per area, with breadcrumbs
   and ⌘↑ / ⌘↓ moving between them the way Finder does.

## 7. What it might take

- **Exists:** link resolution already recognises directory targets; subsystems store `root_paths` and `kind`
  `directory`; members, mentions, locks and findings all carry paths, so "everything under a prefix" is a query
  over data the index has; capsules already accept `paths`; the System page sections and the reader's living
  references can be reused.
- **Missing:** a bounded path-prefix read (the b2-24 "revisit if" note asks for the same thing), per-folder
  rollups (file counts, last change, findings) that stay cheap on kernel-size trees, a folder route in the URL
  scheme and navigation stack, the breadcrumb in the reader header, and the concentration rule for grouped rows.
- **Scale:** the page reads one folder level at a time with capped lists ("… 4,012 more", filter field like
  Finder's), rollups computed per folder at index time rather than per request, and monorepo roots that simply
  open as folders with their packages as children. No per-file work on open.
