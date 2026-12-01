# Plumb's main pages, as one product (lead-139, 2026-11-27)

Status: holistic review for the PO. Folds in the Decisions and Ideas redesign. The bar is CLAUDE.md (the person can't
ask us anything) and design/quality-bar.md. Value comes first; the award comes from that value. Verdicts are
checked against design/award-research.md §4 ("what wins", cited as W1-W15).

## 1. Who uses Plumb and what they hire it for
Two profiles (design/ideas.user-profiles.md): developers, and people who are not technical (product owners,
designers, writers, managers), likely the bigger group. Profiles set defaults and wording; they never hide a page.
1. **Can I trust this page?** Read a document and know whether it is still true. *Benefit: nobody acts on a page that
   is out of date without being told so first.*
2. **What needs me today?** *Benefit: a few minutes a day keeps a project's documents honest, and then you're done.*
3. **What is this project, or this part of it?** *Benefit: understand an area (what it does, what's written about it,
   what's wrong) without reading code or asking an engineer.*
4. **Why did we do it this way?** *Benefit: the reason behind a choice, and what was set aside, is one question away,
   with a plain answer to "does it still hold?".*
5. **Give AI agents the right context** (mostly developers). *Benefit: agents read current rules and stop repeating
   claims a person already marked wrong.*

## 2. Page by page
Sidebar today: Today · Systems, Decisions, Ideas · Documents, Agent Context · Timeline, Agents, Findings (with
children Safe to Archive, Conflicts, Agent Files, Held by Quiet Start). Plus the reader, folder and file pages, ⌘K,
Settings, the menu bar extra and the indexing footer. The test for each page: one job, clear on first use (W2,
W3); it handles failure well (W6); it makes a hard thing approachable for a non-technical person (W15).

| Page | Job | Verdict | The one change that matters most |
|---|---|---|---|
| **Today** (b2-47 briefing) | 2 | Right idea and the closest to an award: sentence first, a short ranked handful, stacks, one item at a time, an ending: one job, and it leaves things out (W2, W11). The ranking is a guess (severity, kind, recency) because the daemon has no reach field. | Rank by consequence from the daemon (pp-11), so the handful really is what matters most. |
| **Reader** (document page) | 1 | The heart of the product. Pins, Thread pane, Find, link clicks and probable links are strong. But "is this still true?" sits in marks and seals, not in words. | A header sentence in plain words, using the shared health words, with a click to the statements in question (pp-10). |
| **Folder page** (b2-40, b2-48; root = project home) | 3 | Right concept. Overview for readers, Files for developers, seal on the switcher. Gaps: arriving from a file doesn't select it, no folder link to copy. | Make it the project's front door: Today's sentence and the sidebar repo name lead here (pp-13). |
| **File page** (b2-43) | 3 | "Documents about this file" with their sentences is the benefit, and it's built. "Last changed, by whom" has no data. | Share one place-page layout with the folder and System pages (header, About, Documents, Decisions, Needs a look, Contents/Code). |
| **Systems** (b2-24; gallery b2-52 running) | 3 | The list and treemap won't win with readers. The gallery fixes the first look; the map is a jury moment once there is edge data. | One system card, reused on folder Overview and the file page (pp-08). Coverage becomes the health line and a sort, not a separate view (see §6). |
| **Documents** (b2-27) | 3 | Finder-grade: cards, list, folders, lenses, grouping. A good library, but the cards don't say in words whether each document is up to date. | Health line in the shared words on every card and row (pp-01). |
| **Findings** (b2-26) | 2 | Powerful for developers, but it is a database, and it fails W2 and W3: a scope bar, groups by type and next-state verbs that differ from Today's. For readers it repeats Today. | Make it "everything", behind Today's handful: the same item view and plain choices as Today (pp-04); its sidebar children become lenses (pp-03). |
| **Decisions, Ideas** (b2-07, b2-29) | 4 | Complete data, but reads as a register. See §5. | The decision itself as the title, and "Still holds?" in words. |
| **Agent Context** (b2-12, b2-26) + **Agents** (scaffold) | 5 | Agent Context is useful to developers. Agents is an empty scaffold (M7c). Two rows for one job. | **Merge:** one "Agents" page with lenses What They Read, Rules, Sessions (pp-12). Start it with one sentence: "When an AI agent works here, this is what it reads." |
| **Timeline** | 3 | Basic day list of commits. Fine for v1, not award material. | Don't invest in v1; "Recent" sections on place pages carry the benefit. Keep the page. |
| **⌘K** (b2-28, b2-33) | 3, 4 | Fast fuzzy search is built. The approved read-back concept is the step from good to memorable: the signature interaction people tell others about (W4). | Build read-back slice 1 (pp-09): tokens, one "understood" line, the answer row first. |
| **Settings** (b2-14, b2-23, b2-31) | n/a | Native and correct. Profile cards with "What this changes" are good. | None now; list each new profile default there as it lands. |
| **Menu bar extra** | 2 | A calm glance per repository. | Use Today's opening sentence word for word: one voice (pp-14). Later, a widget showing the same sentence (W7). |
| **Indexing footer, activity log** (b2-22, b2-32) | all | Honest and steady. The log console is developer detail, correctly behind Show Activity. | One shared "Plumb is still reading" state on every page, same words, same progress (pp-02). |

## 3. How the pages fit together
**The path.** Open Plumb → Today says in one sentence what's worth your judgment → you work the handful (the focused
item shows the claim beside the evidence) → the ending says you're done. From any item, "Show in document" opens the
reader at the statement. From the reader, the breadcrumb (⌘↑) climbs doc → folder → system, and each place page lists
what's written about it, the decisions that apply and what needs a look. "Why?" questions go through ⌘K to a decision.
A reader lives in Today, the reader and the place pages. A developer adds Findings, Documents, Agents and the List
views. Back/forward, tabs and ⌘-click work the same on every page.

**What every page shares (one product, not ten screens):**
- **One card language.** One card anatomy (title, one-line summary, health line in words, counts, trailing marks with
  tooltips) for documents, systems, decisions and ideas. Today keeps its larger briefing card, same parts.
- **One lens bar.** CategoryBar (b2-27) on every list page: Documents, Findings, Systems, Decisions, Ideas, Agents.
  ⌃⌥1-6 picks a lens, ⌥⌘1-3 the view, the more button holds Group/Sort/Show.
- **One health vocabulary, in words.** Every page uses the same five phrases and nothing else: **Up to date** ·
  **May be out of date** · **Needs a look** (someone should decide) · **Not checked yet** · **Checking…**. Counts say
  "3 need a look". The developer register may add the finding kind after it, never instead of it.
- **One set of states.** Loading, still reading (with progress), empty (what Plumb is doing about it), offline
  (Reconnect Now), failed (Try Again), filtered to nothing (Clear Filters). One component, one set of strings.
- **One item view, one set of choices.** A thing that needs a look reads the same in Today, Findings, the reader
  and place pages: claim, evidence, "Update the doc" / "This is still true" / "Not important", ⌘Z undoes it.
- **One agent action.** "Copy for an AI Agent" (⇧⌘C) everywhere. Today it is "Copy Agent Context", "Copy as agent
  brief" and "Copy fix for an AI agent".

**Inconsistencies today:**
- CategoryBar is used on Documents only. Findings has its own filter bar, Decisions and Ideas use toolbar menus,
  Systems a List | Coverage switch.
- Health words collide: "Needs you", "needs your judgment", "worth your judgment", "need attention", "problems",
  "Drifting", "Out of date", "stale", "open findings". The sidebar repository state says "Drifting", Documents says
  "Needs attention", Agent Context counts "problems".
- Four card types: DocumentCard (PlumbShell), KnowledgeCard and FindingCard (PlumbDesign), Today's briefing card.
- Profile seals show on the folder and file pages only. The WordRegister seam (b2-38) exists, but no string uses it
  yet, so readers still see "Findings", "Agent Context", raw paths and commit ids.
- Today's choices ("This is still true") and Findings' verbs ("Confirm problem", "Mark intentional") act on the same
  thing with different words.
- Each page words its waiting state differently: "Still reading this repository", Today's "checks settle", the
  reader's own indexing view, the folder page's loading view.
- The Conflicts and Agent Files sidebar rows are scaffolds; Agents is a scaffold.

## 4. What a jury would remember
Both moments are rooted in jobs 1 and 4. They are W4 (a signature people describe), W15 (verifying docs made easy for
non-technical people) and W5 (a real-world model: an editor's margin note saying "check this"; a colleague who
remembers why).
1. **The page that knows when it's wrong.** You open a spec. The header says "2 statements here may no longer be
   true" in plain words. One click puts the sentence beside the code as it is now, with the difference marked, and
   one plain choice. It is the same view Today uses, so you learn it once. Root: job 1. No other doc tool does this.
2. **Ask why, get the reason.** In ⌘K you type "why sqlite". Before you finish, Plumb reads it back ("Decision ·
   storage") and the first row is the answer: the decision in one line, the reason quoted from the source, and
   "Still holds" or "Something it depends on changed". Root: job 4. Decisions stop being a file nobody opens.
The Systems map (zoom from the map into a system) is a strong third once systems.graph exists. Under all three sit
W6 ("Plumb is still reading" and offline written as full, calm sentences, pp-02) and W8 (each moment works fully
with VoiceOver and Differentiate Without Colour, because health is in words, not dots). Leave out what doesn't
serve these (W2): no new pages in v1 beyond those listed here.

## 5. Decisions and Ideas (folded in from the planned redesign)
**Job.** "Why did we do it this way?" and "What did we consider and set aside, and when should we look again?"

**What's built (b2-07, b2-29).** Decisions: list with group, sort, filter and search; a page with options,
assumptions, replaces/replaced by, tripwires with their hits, Copy as agent brief, and a "Possible decisions" group.
Ideas come from Alternatives, Rejected, Deferred and Future work sections and TODO comments, with reasoning, why not,
revisit when and related paths. Ideas are listed by Revisit First or Title, since they carry no date.

**Verdict.** Complete for a developer, but it reads like a register: rows named after files, statuses in their own
words, tripwires as a developer table. A reader's three questions are buried: what did we decide, why, and is it
still true? It would not win as it is.

**Decisions, redesigned.**
- **Cards** in the shared language. The title is the decision itself ("Poll at 10 Hz, not events"), not the file.
  Then the status in words, the system, "Decided in March", and a health line: **Still holds** · **Something it
  depends on changed** (a tripwire was hit; click shows where) · **Replaced by …**.
- **Lens bar:** All, Accepted, Under Discussion (proposed), Possible (found but not written as a decision), Replaced.
  Group by system or year stays in the more menu. The developer register shows "Proposed" and the basis.
- **The page reads like a short article,** not a form: **The decision** (one large sentence) · **Why** (the reason,
  quoted, with the source linked) · **What else we considered** (each option and why not) · **What it assumes** ·
  **Is it still true?** (tripwires in words: "Plumb watches for a new database library. Not found in the documents
  Plumb has read. New code is checked as it arrives.", then each hit with its line) · **Where it applies** (system,
  folders) · **History** (replaces / replaced by as a short row of cards). Actions: Open Source, Copy for an AI Agent,
  Show System.
**Ideas, redesigned.**
- **Cards:** the idea, one line of reasoning, and "Revisit when …" prominent, because that is the reason to keep an
  idea. Lens bar: All, Open Questions, Deferred, Rejected, Done (the statuses ideas already carry).
- **The page:** The idea · Why it's interesting · Why not now · Revisit when · Related decision, system and files.
  Copy for an AI Agent hands the idea to an agent as a brief.
- **Revisit when** is shown as text with one calm line, "Plumb doesn't watch for this yet", until watching exists.
**Both:** one screen type and model with two sidebar rows (people look for "Decisions" by name, as Mail keeps
mailboxes apart). Both show as cards on System, folder and file pages ("Decisions that apply", "Ideas set aside
here") and as answers in ⌘K. Empty state: "No decisions written down yet. Plumb finds them in decision records,
design documents and code comments." Unbuilt parts (tripwire suggestions, the proposed-to-accepted timeline,
Implemented in) show one calm line or nothing, never a fake control.

## 6. Build plan (ranked; each Sonnet-sized; R = running, Q = queued)
| # | id | One line | Depends on |
|---|---|---|---|
| 1 | b2-51 (R) | Today: a failed judgment brings its items back, with a notice | none |
| 2 | b2-52 (R) | Systems Gallery, the view switcher, profile defaults | none |
| 3 | pp-01 | Health words: one helper and catalog with the five phrases; apply to sidebar, Documents, Systems, Today, menu bar | none |
| 4 | pp-10 | Reader header sentence ("2 statements may no longer be true") that opens the focused item view | pp-01 |
| 5 | pp-03 | CategoryBar on Findings (replaces the filter bar and the sidebar children), Decisions, Ideas, Systems | pp-01 |
| 6 | pp-05 | Decisions redesign (§5): cards, lenses, article page, tripwires in words | pp-03 |
| 7 | pp-02 | One shared state view (loading, still reading, empty, offline, failed, filtered); adopt on every page | none |
| 8 | pp-04 | Findings detail uses Today's focused item view and its three choices; one "Copy for an AI Agent" | b2-51 |
| 9 | pp-06 | Ideas redesign (§5) | pp-05 |
| 10 | pp-11 | Daemon: a reach (consequence) field on Today items; the ranker uses it | none |
| 11 | pp-09 | ⌘K read-back slice 1: tokens, the "understood" line, the answer row (decisions first) | none |
| 12 | sys-map-backend (Q) | systems.graph: edges with a plain label and evidence, computed while indexing | none |
| 13 | sys-map (Q) | Systems Map view | sys-map-backend, b2-52 |
| 14 | pp-08 | One card: KnowledgeCard gains summaryLines; drop DocumentCard; one SystemCard on folder Overview and file page | b2-52 |
| 15 | pp-07 | Plain register live: sidebar names and page titles per profile; reader hides raw paths and commit ids | pp-01 |
| 16 | pp-12 | Merge Agents into Agent Context as one "Agents" page with three lenses | pp-03 |
| 17 | pp-13 | Folder page: select the file you came from, Copy Link (plumb:// folder URL); Today leads to project home | none |
| 18 | pp-14 | Menu bar extra uses Today's opening sentence | pp-01 |
Tests owed by b2-38/40/43/47 stay parked (PO: tests later).

**Changes to approved concepts, and why:**
- **Systems:** the concept has Gallery / Map / List and no Coverage. Retire the treemap as its own view; coverage
  lives in the health line and a "Least documented first" sort. Two switches on one page breaks the view rule.
  For **b2-52**: build the card as a reusable SystemCard, take its health line from one function pp-01 can swap to
  the shared words, and put the profile seal on the switcher as the folder page does. If List | Coverage is still
  there when b2-52 lands, leave it; pp-03 removes it.
- **Today:** its focused item view becomes the one item view for Findings, the reader and place pages. "Worth your
  judgment" stays in the opening sentence, but counts use "need a look".
- **Findings filters:** the sidebar children (Safe to Archive, Conflicts, Agent Files, Held by Quiet Start) become
  lenses (Mail's mailboxes → Photos' filters).
- **File page:** drop the "why did it say no" action until the refusal report has a home page.

## 7. Data gaps (show one calm line or nothing; never fake it)
- Today: no reach/impact field on items (pp-11); no snapshot on TodayItem, so the developer line lacks it.
- Systems: no dependency edges (sys-map-backend); Planned and Removed statuses exist only in the demo; no "code
  changed since verified", locked dependencies or per-file change age.
- Decisions: no decision-to-code edges (Implemented in), no status history (timeline), no op that writes a
  tripwire (suggestions), no cheap per-branch compare.
- Ideas: no date; "revisit when" isn't watched.
- File page: no per-file "last changed, by whom" (needs a history source that isn't per-commit, for kernel-size
  repos); the impact engine isn't an op, so only linking and mentioning docs show.
- Health per document for readers: freshness and validity exist; "Not checked yet" must stay distinct from "Up to
  date". Never round it up.
- Safe to Archive: no rule says "superseded". Indexing: index.progress carries no failure, so the footer can't look
  "stopped". ⌘K: text search follows the main checkout, not the chosen branch; no search across repositories.

## 8. Questions for the PO (only real trade-offs)
1. **Sidebar: merge Agents into Agent Context, and turn the Findings children into lenses?** The sidebar drops from
   13 rows to 8. Developers lose one-click rows for Conflicts and Agent Files (one more click via a lens).
   **Recommendation: yes, do it** (pp-03, pp-12). A shorter sidebar reads as one product (W2); Mail and Photos put
   filters inside the view.
2. **Retire the Systems coverage treemap as a view?** It is built and works, but four views on one page is too many,
   and the gallery health line says the same thing in words. **Recommendation: yes, retire it** in pp-03. Keep coverage as the health line and a "Least documented first" sort.
3. **Decisions and Ideas: one sidebar row or two?** One row with a lens is tidier; two rows are easier to find by
   name. **Recommendation: two rows, one shared screen** (pp-05, pp-06).
4. **Timeline in v1:** invest now, or leave it basic and put "Recent" on the place pages? **Recommendation: leave it
   basic for v1** and queue no Timeline task; place pages carry "Recent" (v1 is for funding, W2).
Settled by convention, no question needed: new windows open on Today for both profiles (Mail opens on its inbox,
and Settings › General can change it); plain-register page names follow the approved profile rule.
