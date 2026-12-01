# Drill-in navigation: one model for every collection page (nav-00)

Status: spec for builders (nav-00, 2026-11-28). PO direction 2026-11-28, lead recommendation approved. The bar is
CLAUDE.md, design/quality-bar.md and design/award-research.md (W1-W15). It extends design/ideas.systems-redesign.md and
replaces the rail part of decisions/sys-nav.md. Decisions that need the PO are in §11.

## 1. The model
A collection page has two states.
1. **Overview.** The app sidebar on the left; the page's cards (or Map) across the rest of the window.
2. **Drilled in.** Opening a card makes **that card become the detail page** on the right. In the same motion:
   - **the sibling cards shrink into a narrow column** on the left, one row each: icon, name and health word;
   - **the app sidebar slides away**, as Mail and Notes collapse theirs.

   ⌃⌘S (View › Show Sidebar) or the toolbar's sidebar button brings the sidebar back.

**Back plays the exact reverse.** It runs from ⌘[, Esc, ⌘↑, a two-finger swipe, the toolbar back arrow or the
breadcrumb's collection segment.

- **Three columns at most:** sidebar (if shown), narrow column, detail.
- **A deeper drill** (a decision card on a System page) **replaces the right side only.** The narrow column stays.
  Back from it reverses that one move.
- **The narrow column is Mail's message list.** Click or ↑↓ shows that item in the detail at once. Type-select and
  Home/End work. It is a native `List` with selection, so highlight, focus and VoiceOver come from the system.

**Why this and not the alternatives:**
- **Icon-only rail (sys-nav's direction, web dashboards).** It fails CLAUDE.md: an icon nobody can name is noise.
  Twelve cube-like glyphs can't be told apart without names, and hover tooltips are not a way to browse. Mail, Notes,
  Reminders and Finder's sidebar always show names. Rows keep the name and the health word; the icon helps you
  scan but never carries the meaning alone.
- **Finder column view.** It fits trees of equal levels (folders in folders). Our collections are one level of rich
  items whose detail is a full page, not a preview. The columns would scroll sideways, each would be too narrow
  for a System page, and there would be no overview of cards. Finder keeps column view for the folder pages.
- **Mail's three columns** is the platform's answer for "a collection, one item open, its siblings one click away"
  (W1, W3, W5). The drill-in motion adds what Mail lacks: an overview you can browse first, and a move that shows
  where things went (W4, W10).

**Where it applies:** Gallery (cards) and Map views. **List views keep today's table with the page beside it**
(Mail's own split; developers compare rows while reading one). Opening from a List row does not drill in; see §11.4.

## 2. The motion spec
**The spring.** One spring for every move: `DrillMotion.spring = .spring(response: 0.42, dampingFraction: 0.86)`
(no bounce, settles in about 450 ms).
- One constant in `Navigation/DrillMotion.swift`; nothing else defines a curve.
- **Interruptible:** every moving value is plain view state animated with this spring, so a reverse or a retarget
  mid-flight keeps the velocity (SwiftUI springs retarget). No `Task.sleep` timers. sys-nav's 400 ms `settling`
  sleep goes.

**The flight layer.** Real views never animate their layout.
- `DrillFlightLayer` is an overlay above the page's whole content area (one coordinate space). It draws a light
  stand-in for each visible card: its surface, icon and title.
- **Sources:** each card publishes its frame, icon frame and title frame with `anchorPreference` (`.drillSource(id)`).
  Lazy cards that are off-screen don't exist, so they don't fly.
- **Targets are computed, not measured.** Row frame = column origin + top inset + index × row height. The row
  height is fixed per text size (`@ScaledMetric`). The column's first scroll is chosen so the open row sits in the
  middle, so the targets are known before the first frame. Nothing waits on `List` layout, and `List` internals
  never take part in the flight.
- The detail page and the column are laid out **once, at their final size, at t = 0**, under opacity 0. During the
  flight nothing re-lays out: only stand-in transforms and opacity change.

**Open (t in ms from the click; times are where the spring is, roughly):**

| What | Moves or fades | Timing |
|---|---|---|
| Opened card's surface | Frame flies to the detail area's frame; corner radius goes from card radius to 0 | 0 to settle |
| Opened card's title | Moves to the page title's position. Two copies (card size, page size) cross-fade along the same path; text is never scaled, so it never blurs | 0 to settle; cross-fade 120-300 |
| Opened card's summary, counts, marks | Fade out | 0-120 |
| Detail page content | Fades in over the landed surface; no scale, no slide | 180-380 |
| Each visible sibling card | Surface flies to its row frame; icon and title fly to the row's icon and title slots (title by cross-fade, as above) | 0 to settle |
| Sibling summaries and counts | Fade out | 0-100 |
| Row health words | Fade in | last 150 |
| Rows with no visible source card | Fade in with no movement and no stagger | last 150 |
| App sidebar | Collapses with the same spring (`columnVisibility`, animated) | 0 to settle |
| Breadcrumb | New last segment cross-fades in | 0-150 |
| Stand-ins | Removed at settle; real column and page are already in place | settle |

**Back:** the same table run backwards.
- The overview stays in the tree while drilled in (opacity 0, hit-testing off, hidden from VoiceOver), at its saved
  scroll position, so the card frames are real (qa-04's symmetric-Back approach).
- **If another item was picked in the column**, the detail flies back into *that* item's card. The overview first
  scrolls, without animation, so that card is in view.

**Interruptions:**
- Back during an open, or open during a Back, reverses from where things are.
- A click on another row mid-flight switches the detail's content (120 ms cross-fade) while the geometry finishes.
- A window resize mid-flight jumps to the end state.

**Inside the drill:**
- **Switching items in the column** (click, ↑↓) does not fly anything. The detail's content cross-fades in 120 ms.
  - The header (icon, title, health word) shows at once from the precomputed row content.
  - The page's sections load after a 150 ms debounce, so holding ↓ never loads a page per row. The selection moves
    with every key press.
- **Deeper drill:** a card on the detail page flies to fill the detail area, using the same spring and stand-ins
  inside the detail's coordinate space. The column does not move.

**Reduce Motion:** no flights, no stand-ins and no sidebar slide.
- One 150 ms cross-fade of the content area, in both directions.
- The sidebar hides and shows without motion.
- Switching inside the column swaps the content with no fade.

**120 Hz rules:**
- Only stand-in transforms and opacity animate.
- No animated blur, shadow radius or material.
- No `body` work per frame: row and card content is precomputed (`SystemCardContent` and its peers).
- Page data loads start at t = 0, off the main actor.
- The frame cost is not measured: timing only warns, and the perf pass owns it.

## 3. One place for where you are
These three always agree. They come from one value, `WindowRoute.drill` (§5).
- **Breadcrumb (ui-01):** `Repo › Systems › Billing`, then `› Poll at 10 Hz, not events` for a deeper drill.
  - "Systems" leaves the drill (the same reverse motion). The last segment is "where you are now".
  - Long paths fold as `Breadcrumb.items` already does.
- **Narrow column:** highlights exactly the item in `drill.item`. It has **no title of its own**; the breadcrumb
  says where you are. When a lens or search narrows the list, its top line is "4 of 12 shown · Show All", so the
  number never hides a filter.
- **Window history:**
  - Going in pushes one step. A deeper drill pushes one step.
  - **Picking another item in the column replaces the current step** (Mail-like: ⌘[ goes back to the overview,
    not through every row you arrowed past). See §11.3.
  - ⌘↑ (Go › Enclosing) goes up one level: detail of a deeper drill → item → overview.
- **Removed:** sys-nav's toolbar "‹ Systems" button. It is a second location indicator next to the breadcrumb, and
  the toolbar back arrow plus the breadcrumb do its job. Esc stays, as the page's `onExitCommand`; a sheet or
  popover takes Esc first.

## 4. The sidebar while drilled in
- Going in hides the sidebar for this drill only (`WindowModel.drillHidesSidebar`). It **never overwrites** the
  saved preference `preferredSidebarVisibility`. Back shows it again.
- If the person shows the sidebar while drilled in (⌃⌘S, toolbar button, dragging the divider), it stays shown for
  the rest of that drill. That window then **stops auto-hiding** until the window closes (Notes keeps what you last
  chose). This flag is restored with the window.
- **Width priority:** detail (min 480 pt) > narrow column (min 200 pt) > sidebar.
  - Showing the sidebar in a window too narrow for all three hides the column. View › Show *Systems* List
    (⌃⌘L) brings it back, and the breadcrumb's "Systems" segment gets a menu of the siblings.
  - Names are never dropped to make room.
- **Column width:** 240 pt by default, drag to resize from 200 to 320 pt. It is remembered per page (SceneStorage).
  Rows truncate the name at the end, with the full name in the tooltip. The health word never truncates: the name
  gives way first.

## 5. Model and state restoration
- `WindowRoute.step: String?` (sys-nav) becomes `drill: DrillPath?`, where `DrillPath = { item: String; nested:
  DrillItemRef? }` and `DrillItemRef = { kind: SidebarDestination; key: String }`. It is Codable. An old `step`
  string decodes as `DrillPath(item: step)`.
- **Restoration:** a relaunch reopens drilled in with no motion.
  - The column scrolls so the item is in the middle, and the detail loads by key.
  - The overview's scroll anchor is kept in SceneStorage per page, so Back after a relaunch returns to the opened
    card.
  - The Map keeps `savedViewport`.
- `SystemsPlace` becomes `DrillPlace`, the same shape for any page: `item`, `nested`, `enter(key)`, `select(key)`
  (replaces the step), `enterNested(ref)` and `leave()`. `SystemsReturnMemory` becomes `DrillReturnMemory`.
- Changing View › as… while drilled in leaves the drill first (kept from sys-nav).

## 6. Per-page mapping
Every row is **icon + name + health word**, one line, built once from the page's card content. Where a page has no
health, it uses its status word from the shared vocabulary (product-pages §3).

| Page | Card (overview) | Row (narrow column) | Detail | Deeper drill | Notes |
|---|---|---|---|---|---|
| **Systems** (reference) | SystemCard | system symbol (§7) · name · "Up to date" / "3 need a look" | SystemPage | Decision, idea or document card on the page → that page | Map: node → page flight is nav-06 |
| **Decisions** | DecisionCard (title is the decision) | status symbol · decision · "Still holds" / "Something changed" / "Replaced" | DecisionPage (article, pp-05) | "Replaced by" card → that decision | Lens and search carry into the column |
| **Ideas** | IdeaCard | status symbol · idea · status word ("Deferred", "Rejected") | IdeaPage | Related decision card | "Revisit when" stays on the card, not the row |
| **Documents** (Cards view) | DocumentCard | kind symbol · title · health word | The reader, embedded as the detail | none (links open as today) | Breadcrumb `Repo › Documents › Title`; File › Show in Enclosing Folder for the folder path. §11.5 |
| **Findings** | Today-style item card (pp-04), full width, grouped | severity glyph · claim (one line) · "Needs a look" | Focused item view (pp-04) | "Show in document" → reader in the detail | Its overview becomes full-width cards. Today's split with an empty "Nothing selected" pane goes |
| **Agents** (pp-12) | Session or rule card per lens | agent symbol · name · state word | Session or rule page | none | Scaffold lenses keep their "Coming in a later version." line |

**Out of scope, and why:**
- **Today:** it shows one item at a time on purpose.
- **Folder and file pages:** Finder's model; ⌘↑ already climbs.
- **Timeline:** basic in v1.
- **⌘K.**
- **List views** (§1).

## 7. System icons
- **Curated list:** about 150 SF Symbols in `Navigation/Icons/CuratedSymbols.swift`. Each entry has a symbol name,
  a plain name (for VoiceOver and the picker's search) and keywords. Examples:
  - `creditcard` (billing, payment, invoice);
  - `person.2` (accounts, users, auth);
  - `envelope` (mail, notify);
  - `server.rack` (api, backend, daemon).

  Only symbols available on our deployment target go in the list. There is a test for that later.
- **Matching:** tokens from the system's name (weight 3), folder names (2) and summary (1), scored against the
  keywords. Ties go to list order. Siblings are de-duplicated greedily: if two systems want the same top symbol,
  the weaker match takes its next best. A score of 0 gets `square.stack.3d.up` (the generic system symbol).
- **Stable:** the first pick is stored, so new systems or new summaries never reshuffle icons.
  - Stored per repository and system key in `SystemIconStore`, a JSON file in Application Support. It moves to the
    daemon later if icons need to sync.
  - A stored pick is never recomputed. Only "Use Automatic Icon" clears it.
- **Change Icon…** (Reminders' list icons):
  - In the context menu of the card, the row and the System page's action menu.
  - It opens a popover: a grid of the curated symbols with a search field (searches plain names and keywords).
    Return picks; Esc cancels.
  - Under the grid, "Use Automatic Icon" clears the stored pick. ⌘Z undoes either.
- **Display:** always shown beside the name, never alone.
  - Monochrome (secondary label colour; accent only on the selected row), so colour stays meaning health.
  - Hidden from VoiceOver on rows, because the name says it. The picker speaks each symbol's plain name.
- **Seam (note only, follow-up nav-ai-icon):** matching sits behind `SystemIconPicking`
  (`func pick(_ input: SystemIconInput, from: [CuratedSymbol]) async -> CuratedSymbol.ID?`). The keyword matcher is
  the v1 implementation. Later the on-device AI (M9) picks from the **same list** through this protocol.
  - It falls back to keywords when the model is unavailable.
  - It never overrides a stored or user pick.
  - The UI never calls a keyword pick "AI".
- Decisions, Ideas, Documents, Findings and Agents use fixed symbols for kind and status, not chosen icons.

## 8. States in the narrow column
The column uses the shared states (pp-02 `StateView`, same words), shown as a top line above the rows. They never
replace the rows, because the rows are where you are.

| State | Column shows | Detail |
|---|---|---|
| Loading (restored into a drill before the list arrives) | "Loading systems…" with a small spinner; no fake rows | The page loads by key on its own |
| Still reading (indexing) | Rows, plus "Plumb is still reading this repository. More systems may appear." with progress. New rows insert without moving the selected row (scroll anchored to it) | Unchanged |
| Failed | "Couldn't load systems." · Try Again | Unchanged if it has loaded; its own failed state if not |
| Offline | "Not connected to Plumb. Showing what was last loaded." · Reconnect Now. Rows stay | Same line in the page's own state |
| Filtered | "4 of 12 shown · Show All" | Unchanged |
| Open item gone (removed by a re-read, or the scope changed) | No row selected | "Billing is no longer in this repository's latest reading." · Back to Systems |
| Collection empty | The drill can't stay: it leaves with no motion to the overview's empty state, and VoiceOver announces it | n/a |

Counts in the column change only with a line saying why ("Plumb is still reading…" or "4 of 12 shown"), never
silently.

## 9. Accessibility and keyboard
- **Open:** Return, Space, double-click, or VoiceOver's default action on a card.
- **In the column:**
  - Keyboard focus goes to the selected row, so ↑↓ browse at once.
  - → or Tab moves into the detail, and ⇧Tab returns.
  - ⌘[ / Esc / ⌘↑ leave.
- **On leaving:** focus returns to the card that is now open (or the one picked last). It is scrolled into view.
- **VoiceOver:**
  - The column is a list labelled "Systems, 12 items". Each row reads "Billing, Up to date, selected" with the hint
    "Shows this system's page."
  - Going in posts one announcement: "Billing. Systems list on the left; use the arrow keys to move between
    systems."
  - Leaving announces "Back to Systems". Switching rows announces nothing extra, because the row read is enough.
  - The stand-ins are hidden from VoiceOver.
- **Display settings:**
  - Reduce Motion: §2.
  - Reduce Transparency: the column background is solid `bgRaised`, not a material.
  - Increase Contrast: the system selection.
  - Differentiate Without Colour: the health word is always text, and the glyph shape differs by tone.
- **Text size:**
  - Row height and the column's minimum width scale (`@ScaledMetric`).
  - A long, pseudo-localised name truncates with a tooltip and never clips the health word.
- **Menus:** Go › Back, Go › Enclosing, View › Show Sidebar and View › Show *Systems* List are all in the menu bar
  with their shortcuts. Edit › Change Icon… is enabled when a system is selected or open, and the same item is in the context menus.

## 10. What happens to sys-nav
**Kept:**
- the history wiring (`WindowRoute.step` → `drill`; `ShellWindowRoot` injects the place);
- the return memory (gallery anchor, map `savedViewport`);
- `SystemCardContent` precompute;
- Esc to leave;
- View › as… leaves the drill;
- qa-04's symmetric Back (overview kept in the tree);
- List keeps its table and page.

**Replaced:**
- `SystemsRail` (custom `LazyVStack`, fixed 220 pt, `cube` for every row, health *shape* only, its own title) →
  `DrillColumn` (native List, resizable, symbol + name + health *word*, no title).
- `SystemsOpenLayout` matched-geometry surfaces and the `settling` sleep → `DrillContainer` + `DrillFlightLayer`.
- The rail switch as a history push → replace (§3).
- The toolbar "‹ Systems" button → removed (§3).
- `SystemsPlace` → `DrillPlace`.
- The rail's "arrows move focus, Return switches" → arrows show at once with a debounced load (§2).

## 11. Lead/PO decisions
Checked against Ive ("inevitable", "we fill space because we can and not because we should") and W1-W15. Where I'd
do better than the brief, I say so.
1. **Auto-hide the sidebar on drill-in: yes, as directed, with one change.**
   - Mail and Notes don't actually hide their sidebar when you open an item; they hide it for width. Hiding it
     gives the detail the room a System page needs, and it makes "going in" read as a place.
   - But a person who shows the sidebar again has told us their preference. So the window stops auto-hiding (§4)
     instead of fighting them every time.
   - **Recommend: approve.**
2. **Arrows show at once (Mail) instead of sys-nav's "arrows move, Return switches".** This is what the PO asked
   for. The debounce keeps it cheap. **Recommend: approve.**
3. **Picking in the column replaces the history step rather than pushing one.** sys-nav pushed. Pushing makes ⌘[
   walk back through every row you passed, which nobody expects (Mail has no such history; Safari doesn't push
   per scroll). **Recommend: replace.**
4. **List views don't drill in.** They are already Mail's split, and a developer reading one row against others
   needs the wide table. The cost is two behaviours on one page, but each matches its view, as Finder's views do.
   **Recommend: keep the split.** The alternative is drilling from List too, so the table collapses into the
   column.
5. **Documents' detail is the reader, with the breadcrumb `Documents › Title`** (not the folder path) when opened
   from Documents. Mail shows a message under the mailbox you opened it from. The folder path stays one command
   away. **Recommend: approve.**
6. **Ive check: "card becomes the page" is inevitable only if the text never blurs or jumps.** That is why titles
   cross-fade along the path instead of scaling, and why only stand-ins animate. "Fill space because we can": rows
   carry no summary or counts, only what you need to choose. Icons stay monochrome, so colour keeps one meaning
   (health). No stagger, bounce or parallax: motion explains where things went (W10) and nothing else.
7. **Findings loses its empty right pane and gains a full-width overview.** This is a bigger change for developers
   than for readers. It follows pp-04's item view. **Recommend: approve, after pp-04's view is in.**
8. **Map drill-in (node → page)** comes after the Systems reference, as nav-06. Until then, Map → page is the
   Reduce Motion cross-fade, as today.

## 12. Build plan
All tasks run on Sonnet, built in token-limit mode (they must compile; tests are owed under nav-12). New shared
code goes in a new folder, `clients/apple/packages/PlumbShell/Sources/PlumbShell/Navigation/`, with strings in
`Resources/Navigation.xcstrings`.

**In-flight conflicts:**
- **qa-04** (another session) owns `Knowledge/**`, `Library/**`, `Findings/**` and `Window/Content/ScaffoldDestination.swift`.
  It has also asked the lead for a one-line `ShellWindowRoot` change.
- **qa-08** owns `Sidebar/**` and `Scope/**`.
- So only **nav-01 and nav-03 can start now**. nav-02 starts after both have landed (it touches `ShellWindowRoot`
  and sidebar visibility in `WindowModel`). Every page cutover starts after qa-04 lands.

| id | Scope (files) | What | Depends on |
|---|---|---|---|
| **nav-01** | `Navigation/DrillMotion.swift`, `DrillContainer.swift` (overview/opening/open/closing phases, Esc, focus hand-off, announcements), `DrillFlightLayer.swift` (anchor prefs `.drillSource`, stand-ins, computed row targets), `DrillColumn.swift` + `DrillRow.swift` (native List, resizable width, states of §8), `DrillPlace.swift` (`DrillPath`, `DrillItemRef`, `DrillPlace`, `DrillReturnMemory`), `Resources/Navigation.xcstrings` | The generic drill-in, page-agnostic and generic over a row-content protocol (`DrillRowContent`: id, key, symbol, title, healthText, healthHelp, tone). Includes a demo preview host with fake data | none. **Start now** |
| **nav-03** | `Navigation/Icons/CuratedSymbols.swift`, `SymbolMatcher.swift`, `SystemIconStore.swift`, `SystemIconPicking.swift` (seam), `ChangeIconPopover.swift` | §7: list, matcher with sibling de-dup, store, picker popover, undo hooks. Not yet wired into Systems | none. **Start now** |
| **nav-02** | `Core/WindowRoute.swift` (`step` → `drill`, Codable migration), `Window/Model/WindowModel.swift` (`drillHidesSidebar`, stop-auto-hide flag, `replaceStep`, `goUp` leaves a drill level, restoration), `Window/Views/ShellWindowRoot.swift` (inject `\.drillPlace` for every collection destination; animated `columnVisibility`), `Window/Chrome/Breadcrumb.swift` (drill segments, siblings menu), `Commands/CommandRegistry.swift` + `CommandHandlers.swift` (View › Show *X* List ⌃⌘L) | Window side of §3-§5 | nav-01; **qa-04 and qa-08 landed** |
| **nav-04** | `Knowledge/SystemsScreen.swift`, `Knowledge/Gallery/SystemsGalleryView.swift`, `SystemCardView.swift`, `SystemCard.swift` (row content, icon), `Knowledge/SystemPage.swift` (title anchor, icon, Change Icon…); delete `SystemsRail.swift`, `SystemsOpenLayout.swift`; shrink `SystemsPlace.swift` to an alias or delete; `Resources/Knowledge.xcstrings`, `SystemsGallery.xcstrings` | **Systems reference cutover**: Gallery drill-in on the shared parts, icons wired, toolbar "Systems" button removed | nav-01, nav-02, nav-03; qa-04 landed |
| **nav-05** | `Knowledge/SystemPageSections.swift`, `SystemPage.swift`, `DecisionPage.swift`, `IdeaPage.swift` (hosting inside the detail) | Deeper drill: a card on the System page replaces the right side; breadcrumb fourth segment; Back reverses | nav-04 |
| **nav-06** | `Knowledge/Map/SystemsMapModel.swift` (node rect in view space), `SystemsMapView.swift` | Map node → page flight, using a node rect as the flight source | nav-04 |
| **nav-07** | `Knowledge/DecisionsScreen.swift`, `DecisionCard.swift`, `KnowledgeScreens.swift` (only if the split helper changes) | Decisions: full-width card overview, drill-in, lens and search carried into the column | nav-04 |
| **nav-08** | `Knowledge/IdeasScreen.swift`, `IdeaCard.swift` | Ideas, same as nav-07 | nav-07 (shares the pattern; not the same files) |
| **nav-09** | `Library/DocumentsLayout.swift`, `DocumentCardsView.swift`, `DocumentsDestination.swift`, `LibraryHosts.swift`; Reader host embedding (Reader/ host file, read-only API use) | Documents Cards: drill into the reader; breadcrumb `Documents › Title` | nav-04; qa-04 landed |
| **nav-10** | `Findings/FindingsScreen.swift` (+ its card/row files) | Findings: full-width item cards, drill into the pp-04 item view; remove the empty pane | nav-04; pp-04 item view in |
| **nav-11** | `AgentContext/AgentContextScreen.swift` | Agents lenses on the drill-in | nav-04; pp-12 |
| **nav-12** | `Tests/PlumbShellTests/Navigation/**`, `design/Renders/navigation/**` | After the token reset: unit (DrillPath migration, history push/replace, `goUp`, matcher and de-dup, icon store); renders of every §8 state, light and dark, long names, Reduce Motion; keyboard and VoiceOver pass | nav-04 (then extend per page) |
| *nav-ai-icon* (follow-up, not scheduled) | M9 side: a `SystemIconPicking` implementation | The on-device AI picks from the curated list through the seam | M9, nav-03 |

**Order:** nav-01 ∥ nav-03 → (qa-04, qa-08 land) → nav-02 → nav-04 → nav-05 ∥ nav-06 ∥ nav-07 ∥ nav-09 ∥ nav-10
(their files don't overlap) → nav-08, nav-11 → nav-12. The lead squashes each one; there is one Knowledge cutover at
a time where files touch (nav-05 and nav-07 both read `KnowledgeScreens.swift`; only nav-07 may edit it).

**Each builder's brief includes:** this doc, CLAUDE.md's cold-user test, design/quality-bar.md §8, and the
no-polling rule. Not measured so far: the frame cost of the flight on a 200-card gallery, and a column of 1,000
rows. Timing only warns.
