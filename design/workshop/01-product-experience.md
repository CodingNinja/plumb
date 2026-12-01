# 01 · Product and Experience Design (Mac app)

**Author:** Mara Lindqvist, product and interaction design
**Date:** 2026-11-13
**Scope:** product identity, mental model, information architecture, every primary screen, signature experiences, onboarding, keyboard, system integration, triage, delight and v1 cuts. Visual tokens belong to Kenji, architecture to Priya, companion and sync to Theo, AI and MCP internals to Ava. I touch those areas only where they shape the experience.
**Sources read in full:** `design.md`, `ai.md.md`, `ideas.md`, `ideas.more.md`. No other top-level idea files existed when this was written.

---

## 0. The design brief in one paragraph

Vibe-coded repositories pile up knowledge faster than anyone can judge it. The app's job is to **do all the observing and organising itself, and ask the human only for judgment.** Every screen is measured against one question from `ideas.more.md`: *does this help the project keep track of what it knows, why it knows it, what it has decided, and whether that is still true?* Every pixel also has to respect one principle: **everything shown is derived, explainable and rebuildable.** If the app can't say why it believes something, it doesn't show it as a fact.

My three non-negotiables for the experience:

1. **Calm by default.** The app is an observatory, not an alarm. It speaks up rarely and is always right when it does: few notifications, no red walls and no score anxiety.
2. **Every claim is one click from its evidence.** Nothing on screen goes uncited. "Why?" is answerable everywhere.
3. **The user's only job is judgment.** Users never tag, file, link or maintain anything. They confirm, dismiss, verify, or say "this is intentional", and the app remembers.

---

## 1. Product name

| # | Candidate | Read | Verdict |
|---|-----------|------|---------|
| 1 | **Plumb** | A plumb line is the reference for what is *true* (vertical). "Out of plumb" means drifted from true. To "plumb the depths" means to investigate. One syllable, works as a verb ("plumb this repo"). | **Pick** |
| 2 | Strata | Layers of history, so it fits archaeology and the time machine well. | Rejected: says "history" but not "truth", and the name is crowded (3D software, finance). |
| 3 | Tidemark | The mark showing how high the water reached. | Rejected: too poetic to explain, and it reads like a marine brand. |
| 4 | Lodestar | Guiding source of truth. | Rejected: overused in SaaS, and it sounds like a consultancy. |
| 5 | Almanac | A yearly record of facts. | Rejected: sounds static, and the app is about living knowledge. |

**Chosen: Plumb**

- **Tagline:** *Keep your repository's knowledge true.*
- **Alternate tagline (marketing):** *What your code knows, why, and whether it's still true.*
- **Positioning:** Plumb is a native Mac app that continuously reads your local repositories and tells you what the project knows, why it knows it, what it has decided and whether that is still true, with every answer traced to evidence in the repo and nothing uploaded without your say.
- **Icon idea (for Kenji):** a glass plumb bob on a fine line, refracting the Liquid Glass background. The menu bar glyph is the same bob in monochrome template form (see delight #1).
- **Flag:** **a trademark search and App Store name availability check is required before committing.** "Plumb" is a common English word and other apps or companies may use it. Fallback forms: "Plumb for Repositories" or "Plumbline". Store the name in one string constant in code from day one so a rename is cheap.

---

## 2. The core mental model (what users should come away with)

Written as the four sentences a user would say to a colleague after one week:

> 1. **"Plumb reads my repo; my repo stays the truth."** It never changes my files. Its database is a cache. If I delete it, Plumb rebuilds it from the repo and git.
> 2. **"It tells me what's a fact and what's a hunch."** Solid things are observed: a file exists, a link is broken, a commit changed this. Dashed things are AI hypotheses and are labelled as such. Things with a seal are what *I* judged.
> 3. **"It organises knowledge, not files."** I think in *Systems* (Engine Trim), *Decisions* (why SQLite) and *Ideas* (what we deferred). Documents are the sources those are built from, and I can always drop down to the exact paragraph.
> 4. **"My only job is to judge."** When something needs a human, it lands in my Inbox as one card with its evidence. I press one key: confirm, dismiss, verified, historical or intentional. It remembers, and it only asks again if the evidence changes.

### 2.1 The evidence grammar (the single most important visual rule)

Every relationship, finding, score and claim in the app carries one of four **grades**. They map one to one onto the direct/structural/semantic impact confidence in `ideas.md` §8 and onto "traceable or explicitly an AI hypothesis" in `ideas.more.md` §14.

| Grade | Glyph | Line style | Meaning | Examples |
|-------|-------|-----------|---------|----------|
| **Observed** | `●` solid dot | solid line | Deterministic. Read directly from files or git. | Broken link, deleted file referenced, doc changed in commit `a83f21d`, frontmatter `status: superseded` |
| **Inferred** | `◐` half dot | dotted line | Structural heuristic with a stated rule. | "Same subsystem" (same folder or module name), "Plan appears complete" (all checkboxes ticked), 68% text overlap |
| **Hypothesis** | `○` ring plus small sparkle | dashed line | An AI interpretation. Always labelled "AI hypothesis", with model id and date in the inspector. | "Describes polling; code is event-driven", "Looks like an abandoned investigation" |
| **Judged** | `✓` seal | solid plus seal | A human decision, stored as a local annotation. | "Verified against `a83f21d` by you", "Intentional: documents the v1 protocol" |

Rules:

- Grades never mix silently. A finding built from an AI hypothesis is a Hypothesis even if it also cites observed facts.
- Hover any glyph to see the "Why" popover: the rule or model, the inputs and the evidence links.
- Kenji owns the exact rendering. My requirement is that it is legible in monochrome and in the companion app, so shape carries the meaning and colour only reinforces it.

### 2.2 The three clocks (age, freshness, validity, never conflated)

Every document and system shows three separate measures, never blended into one number:

```
  AGE                  FRESHNESS                         VALIDITY
  Changed 3 wks ago    8 referenced files changed        Last verified: never
  ●  (observed)        since last verified  ◐            ○ AI: 2 claims doubtful
```

- **Age** is plain time.
- **Freshness** measures how much the surroundings have moved since the baseline (the verification lockfile, or the doc's own last commit).
- **Validity** shows whether the doc is still true: human verification, plus optional AI audit hypotheses.

### 2.3 Authority vocabulary (fixed, small, used everywhere)

The app uses exactly six authority labels. Users learn them once.

| Label | Meaning |
|-------|---------|
| **Source of truth** | The authoritative description of its area right now |
| **Current** | Accurate, describes the present, but not the canonical home |
| **Proposal** | Describes intended or future state (design, plan, RFC) |
| **Working notes** | Investigations, session notes and scratch: hypotheses, not guidance |
| **Historical** | Intentionally describes the past (old protocol, changelog) |
| **Superseded** | Replaced; points at its successor |

Intent (Architecture, Specification, Plan, Investigation, Decision/ADR, Agent instructions, Guide, Reference, Changelog, Notes) is a separate axis from authority. A Plan can be a Proposal or Historical once complete.

---

## 3. The big IA question: knowledge-first or document-first?

### 3.1 Decision: knowledge-first navigation, document-grounded reading

I'm designing a hybrid with a strict rule set rather than a compromise:

1. **Knowledge leads the sidebar.** The first real section after Overview and Inbox is **Knowledge: Systems, Decisions, Ideas**, because those match the questions users actually ask ("what do we know about trim?", "why did we pick SQLite?").
2. **Documents are a first-class peer, not a basement.** The **Sources** section (Documents, Agent Instructions) sits directly below. People still need to find "that file the agent just wrote", and git, agents and the Inbox all speak in files.
3. **Knowledge pages contain no uncited prose.** Every sentence on a System, Decision or Idea page is either a quoted excerpt with a source chip, a deterministic count or list, or an AI summary with every sentence footnoted to source paragraphs and labelled Hypothesis. Clicking any line lands in the Reader at that exact paragraph, highlighted.
4. **The unit of triage stays the document, claim or finding**, because that is what changes in git and what a human can verify.
5. **Graceful degradation.** Systems are derived deterministically first (modules, targets, folders, doc clusters, name matching) and only *labelled or merged* by AI. With AI off, Systems still exist. They are just named after folders and modules. If derivation confidence is low (small repo, under about 15 docs, or flat structure), Overview leads with Documents and Systems shows an honest "Plumb found 2 systems" message.

**Rejected: pure knowledge-first** (Systems, Concepts, Decisions, Investigations, Specifications, Plans, History, Issues as top-level). It makes the app's trustworthiness depend on derivation quality, which pulls AI into the critical path. Eight peer sections also overload the sidebar, and Investigations, Specifications and Plans are really *intents of documents*, so they belong as smart collections under Documents.
**Rejected: pure document-first.** It's a prettier Finder, and the product's whole value proposition (`ideas.md` §14, `ideas.more.md` §12) dies in a file tree.

Where the eight proposed sections went:

| `ideas.more.md` proposal | Lives in |
|---|---|
| Systems | **Knowledge › Systems** (top level) |
| Concepts | Inside System pages and Search as entities. Not top level in v1 (too fine-grained and AI-dependent). |
| Decisions | **Knowledge › Decisions** (Decision Explorer) |
| Investigations / Specifications / Plans | **Sources › Documents** smart collections, by intent |
| History | **Activity › Timeline** plus the **Time Machine** mode (available everywhere) |
| Issues | **Health › Findings** |
| *(new)* Ideas | **Knowledge › Ideas** (Idea Registry) |

### 3.2 The resulting sidebar

```
┌────────────────────────────┐
│ ◉ Telltale            ▾    │  ← repo switcher (one repo per window)
│   main · working tree ▾    │  ← Lens: branch / worktree pill
├────────────────────────────┤
│  ◎ Overview                │
│  ✉ Inbox               7   │  ← badge = items needing judgment
│                            │
│ KNOWLEDGE                  │
│  ⬡ Systems            11   │
│  ◆ Decisions          23   │
│  ✧ Ideas              14 ·2│  ← ·2 = revisit conditions possibly met
│                            │
│ SOURCES                    │
│  ▤ Documents         148   │
│    ▸ Architecture      9   │  ← smart collections by intent
│    ▸ Specifications    6   │    (collapsed by default, auto-populated,
│    ▸ Plans            12   │     never user-maintained)
│    ▸ Investigations   31   │
│    ▸ Decisions (ADR)   4   │
│    ▸ Notes            40   │
│  ⚙ Agent Instructions  3   │  ← AGENTS.md, CLAUDE.md, .cursor/rules… (high stakes)
│                            │
│ ACTIVITY                   │
│  ⏱ Timeline                │
│  ⌬ Agents          ● live  │  ← green dot when an agent session is active
│  ⊹ Map                     │
│                            │
│ HEALTH                     │
│  ⚑ Findings           19   │
│  ⇄ Conflicts           2   │
│  ▦ Quality Report          │
└────────────────────────────┘
```

Badge rules (for calm):

- **Only Inbox shows an attention-coloured badge.** Every other count is neutral secondary text, because it is inventory, not urgency.
- Counts reflect the current Lens (branch or worktree).
- Findings count excludes Dismissed, Historical, Intentional and Verified.
- Search is **not** in the sidebar. It is the toolbar field plus the ⌘K palette, with a full results screen on Return.

### 3.3 Window model

| Element | Decision | Reason |
|---|---|---|
| Main window | **One window per repository** (value-based `WindowGroup(for:)` keyed by repository id) | A repo is the natural scope. Two repos side by side is a real workflow. |
| Tabs | Native macOS window tabs allowed (⌘T opens another repo or the same repo at a different place) | Free from the system and expected by Mac users |
| Navigation | `NavigationSplitView` with sidebar, content and detail. Content column collapses for single-object screens (Overview, Quality Report). | Standard Mac three-column rhythm |
| Inspector | `.inspector` on the trailing edge, context-aware, toggled with ⌥⌘I | "Selecting anything reveals everything the app knows about it" (`design.md` §4) |
| Pop-out reader | Any document opens in its own window (⌥-double-click, or ⌘⌥O) | Reading two docs side by side, or putting a conflict pair on two displays |
| History | Per-window back/forward stack (⌘[ / ⌘]) across all screens, like Safari | Knowledge browsing is link-following, so back must always work |
| Settings | Standard `Settings` scene | Native |
| Menu bar | `MenuBarExtra` (window style), cross-repo | Ambient health |
| Time Machine | A **mode** of the current window, not a separate window | You want to see *this* system page as of February, not a different UI |

Toolbar (Liquid Glass, grouped):

```
[◀ ▶]   Engine Trim › TRIM_CONTROL.md        [main · working tree ▾]  [⏱]   [🔍 Search or ask…  ⌘K]  [ⓘ]
 back/  breadcrumb (click any segment)        Lens pill               Time   search field              inspector
 fwd                                                                  Machine
```

---

## 4. Screens

Each screen below gives purpose, wireframe, key interactions, and empty, loading and error states. Wireframes assume roughly a 1440×900 window and compress gracefully down to a 960×640 minimum.

### 4.1 Overview (the Briefing)

**Purpose:** answer "is my repo's knowledge in plumb, and what needs me?" in five seconds. It reads like a briefing, not a dashboard.

```
┌ Sidebar ┬──────────────────────────────────────────────────────────────────────────────┐
│         │  Telltale                                             main · 12 s ago ●     │
│         │  Mostly in plumb. 3 things need your judgment.                               │
│         │                                                                              │
│         │  ┌ NEEDS YOUR JUDGMENT ───────────────────────────┐ ┌ SOURCES OF TRUTH ─────┐│
│         │  │ ● ENGINE_ARCHITECTURE.md references deleted    │ │ Architecture          ││
│         │  │   engine_gateway.cpp (Source of truth)    ›    │ │  ENGINE_ARCHITECTURE ✓ ││
│         │  │ ◐ 3 new docs from Claude Code overlap 60–70%   │ │ CAN protocol          ││
│         │  │   with TRIM_ARCHITECTURE.md               ›    │ │  CAN_PROTOCOL.md   ◐  ││
│         │  │ ✧ Revisit condition may be met: "CAN event     │ │ Setup                 ││
│         │  │   subscriptions" (new capture doc)        ›    │ │  ⚠ 3 competing guides ││
│         │  │                         Review all in Inbox ⏎  │ │ Agent instructions    ││
│         │  └────────────────────────────────────────────────┘ │  AGENTS.md vs CLAUDE ⇄││
│         │                                                      └───────────────────────┘│
│         │  ┌ WHAT CHANGED IN KNOWLEDGE · last 7 days ───────────────────────────────────┐│
│         │  │ Thu  ENGINE_ARCHITECTURE.md  Changed: communication model polling → events ││
│         │  │ Thu  SMARTCRAFT.md           Created by Codex · Working notes              ││
│         │  │ Wed  ADR-004 SQLite          Decision recorded (register_decision)         ││
│         │  └────────────────────────────────────────────────────────────────────────────┘│
│         │  ┌ SYSTEMS · coverage & freshness ──────────┐ ┌ ACTIVITY ─────────────────────┐│
│         │  │ CAN decoder     ████████  8 docs  Fresh  │ │ ░░▒▒▓▓█▓▒░░░▒▓██▓▒ (heatmap)  ││
│         │  │ Engine controls ███░░░░░  3 docs  Review │ │ 2 agent sessions today        ││
│         │  │ Trim controller ░░░░░░░░  0 docs  Missing│ │ 14 doc changes · 3 unmerged   ││
│         │  │ BLE interface   ██████░░  5 docs  Fresh  │ │   in worktree agent-can ›     ││
│         │  └──────────────────────────────────────────┘ └───────────────────────────────┘│
└─────────┴──────────────────────────────────────────────────────────────────────────────┘
```

- **Headline sentence:** generated deterministically from counts and never by AI, for example "Mostly in plumb", "Drifting: 2 sources of truth reference deleted code" or "All quiet". It is the same sentence the menu bar shows.
- **Interactions:** each row opens its object. Return on the Judgment card opens Inbox triage. Clicking a Source-of-truth row opens that System's authority panel. The heatmap is scrubbable and opens Timeline at that date.
- **"Since you were away"** replaces the "What changed" title after more than 3 days of absence (delight #7).

| State | Design |
|---|---|
| Empty (fresh repo, no docs) | "No documentation yet. That's a clean slate." Below it, a one-line suggestion to connect an agent via MCP so docs it writes get tracked from birth. |
| Loading (first scan) | See §6. The Overview *is* the first-scan screen, with cards filling in progressively. |
| Loading (incremental) | A thin progress hairline under the toolbar plus "Indexing 3 changes…" in the status text. Content stays interactive. |
| Error (repo folder missing or permission lost) | Full-bleed calm panel: "Telltale moved or Plumb lost access." Buttons: [Locate…] [Remove]. The last known index stays browsable read-only and is labelled "Snapshot from 2 days ago". |
| Error (git missing or corrupt) | Banner: "Git history unavailable: showing files only." Timeline and Time Machine are disabled with a reason. |

### 4.2 Inbox (the judgment queue)

**Purpose:** the one place where the human is needed. Everything here can be resolved in one keystroke. It is Mail-like: list, card and inspector.

```
┌ Sidebar ┬ INBOX  7 ─────────────── [All ▾] ┬─────────────────────────────────────────────────┐
│         │ TODAY                              │  ◐ Possible duplicate              Suspected    │
│         │ ▸● Source of truth refs deleted    │  TRIM_PLAN_V2.md  ↔  TRIM_ARCHITECTURE.md        │
│         │    code  · ENGINE_ARCH…  High      │  Created by Claude Code · session 14:02 · main  │
│         │ ▌◐ Possible duplicate              │                                                 │
│         │    TRIM_PLAN_V2.md                 │  WHY                                            │
│         │ ▸○ Claim may be stale              │  ◐ 68% of sections overlap (rule: shingle       │
│         │    "broadcasts at 10Hz"            │    similarity ≥ 0.6)                            │
│         │ ▸✉ New document                    │  ○ AI: both describe the trim state machine;    │
│         │    SMARTCRAFT.md  Working notes?   │    V2 adds calibration. (FM on-device, 13 Nov)  │
│         │ ▸⌬ Agent proposal                  │                                                 │
│         │    Update CAN_PROTOCOL.md §3       │  ┌ TRIM_PLAN_V2.md §2 ──┬ TRIM_ARCH….md §4 ───┐ │
│         │ YESTERDAY                          │  │ The trim controller  │ The trim controller │ │
│         │ ▸⇄ Conflict                        │  │ moves through IDLE → │ moves through IDLE →│ │
│         │    AGENTS.md vs CLAUDE.md          │  │ SEEKING → HOLD…      │ SEEKING → HOLD…     │ │
│         │ ▸✧ Revisit condition met?          │  └──────────────────────┴─────────────────────┘ │
│         │    CAN event subscriptions         │                                                 │
│         │                                    │  SUGGESTED  (never automatic)                   │
│         │                                    │  Mark V2 as superseding? Consolidate?           │
│         │                                    │                                                 │
│         │                                    │  [C Confirm] [V Fine as is] [E Intentional…]    │
│         │                                    │  [X Dismiss] [⌘E Open in Cursor]  [Space Peek]  │
└─────────┴────────────────────────────────────┴─────────────────────────────────────────────────┘
```

- **Item kinds:** New document (classification to confirm), Significant change (semantic change report), Finding, Conflict, Agent proposal (from `propose_change`), Revisit condition possibly met, Agent session receipt with doc debt.
- **Filter menu:** All, Findings, New, Agents, Conflicts, plus a "Hypotheses only" toggle.
- **Auto-resolve:** when the underlying condition disappears (the link gets fixed, a file comes back), the item quietly leaves with a strikethrough fade and lands in "Resolved this week" at the bottom. That's no work for the user and visible proof the app is watching.
- Triage keys are in §8.

| State | Design |
|---|---|
| Empty | The "inbox zero" moment: a small plumb bob at rest and "Nothing needs your judgment. Plumb will let you know." Below it, "Resolved this week: 12 (9 automatically)". |
| Loading | Skeleton rows. The Inbox is never blocked on AI: hypothesis lines load later inside cards with a shimmering "○ Thinking…" line. |
| Error (AI unavailable) | No error. Cards simply omit the ○ lines, and a quiet footnote says "AI hypotheses off: Apple Intelligence is unavailable on this Mac" with a [Why?] link. |

### 4.3 Systems list and the Subsystem page ("Engine Trim")

**Systems list purpose:** the map of the project's parts. It shows a table plus a coverage strip, sortable by doc count, freshness, open findings and recent activity.

```
┌ SYSTEMS  11 ───────────────────────────────────────── [List | Map]  [Sort: Attention ▾] ┐
│ Name              Status        Docs  Code   Source of truth         Fresh   Open  Δ7d  │
│ Engine Trim       Implemented    12    8     TRIM_CONTROL.md ✓       Review   3    ▲    │
│ CAN decoder       Implemented     8   14     CAN_PROTOCOL.md ◐       Fresh    0         │
│ Trim calibration  Proposed ○      2    0     — none —                —        1    ▲    │
│ Config            Implemented     2    5     ⚠ 2 competing           Stale    2         │
└──────────────────────────────────────────────────────────────────────────────────────────┘
  "Proposed ○" = AI hypothesis that this system exists only in docs. Hover: why.
```

**Subsystem page purpose:** everything the repo knows about one part of the system, in one calm page. It is the knowledge-first interface made concrete and it is also the **memory capsule** (`ideas.more.md` §5) in human form.

```
┌──────────────────────────────────────────────────────────────────────────────────────────────┐
│  ⬡ Engine Trim                                                       Implemented ●           │
│  Subsystem · 12 documents · 8 source files · 4 decisions · 2 open questions                  │
│  AGE ● last doc change 3 d    FRESHNESS ◐ 5 code changes since verified    VALIDITY ✓ 9/12   │
│                                                                                              │
│  [Show implementation ⌃⌘J]  [Copy agent capsule ⇧⌘C]  [Handover…]  [Why is this a system?] │
├────────────────────────────────────────────────┬─────────────────────────────────────────────┤
│ IN ONE PARAGRAPH                             ○ │ SOURCE OF TRUTH                             │
│ Controls engine trim positioning and exposes   │ ┌─────────────────────────────────────────┐ │
│ trim state to the helm interface.¹ Position is │ │ TRIM_CONTROL.md        Source of truth ✓│ │
│ broadcast on CAN at 10Hz.² Calibration is      │ │ Verified 2 Nov against a83f21d by you   │ │
│ proposed but not implemented.³                 │ │ 3 of 8 dependencies changed since ◐     │ │
│ ¹TRIM_CONTROL §1 ²CAN_PROTOCOL §3.2 ³TRIM_CAL…│ │ Supersedes OLD_TRIM.md, TRIM_NOTES.md   │ │
│                                                │ └─────────────────────────────────────────┘ │
│ KNOWLEDGE                                      │ Competing: TRIM_ARCHITECTURE.md ⇄ (1 claim) │
│  Architecture (3)   TRIM_CONTROL ✓ · TRIM_ARCH │                                             │
│  Specifications (2) CAN_PROTOCOL · SMARTCRAFT  │ CODE                                        │
│  Investigations (4) 2 abandoned? ○             │  trim_controller.cpp     ● changed 2 d      │
│  Plans (3)          1 complete ◐, 2 open       │  trim_broadcast.cpp      ●                  │
│                                                │  helm_trim_view.swift    ◐                  │
│ DECISIONS                                      │  Entry point: TrimController::tick()        │
│  ◆ Use SmartCraft trim position messages  Acc. │                                             │
│  ◆ Keep control independent of gateway    Acc. │ CLAIMS AT RISK                              │
│  ◆ Poll at 10Hz (not events)          Revisit? │  "broadcasts at 10Hz" — impl changed ◐  ›   │
│                                                │  "max 3 retries" — symbol deleted ●     ›   │
│ OPEN QUESTIONS                                 │                                             │
│  ? Is position calibration persisted?  (2 docs)│ RECENT · ▁▂▅▂▁▁▇ (mini timeline)            │
│  ? Multiple engines supported?         (1 doc) │  Thu  TRIM_CONTROL §4 rewritten             │
│                                                │  Tue  Agent: Claude Code, 3 docs touched    │
│ IDEAS                                          │                                             │
│  ✧ CAN event subscriptions     Deferred  ·met? │ HEALTH  Coverage Good · Fresh Review ·      │
│  ✧ Trim presets per hull       Proposed        │         Conflicts 1                         │
└────────────────────────────────────────────────┴─────────────────────────────────────────────┘
```

- **"In one paragraph":** with AI on, it's a footnoted on-device summary graded ○. With AI off, it's the first paragraph of the source-of-truth doc, quoted and graded ●. The page never goes blank.
- **"Why is this a system?"** opens a popover: "Derived from: `src/trim/` module, 12 docs whose headings or paths mention 'trim', name merged with 'Trim controller' by AI ○." Buttons: [Rename] [Merge with…] [Split] [Not a system]. These are **optional one-time corrections** stored as local annotations, never required.
- **Copy agent capsule** puts a compact Markdown context package on the clipboard: summary, source of truth, decisions with reasoning, open questions, code entry points, claims at risk and token count. It is the same payload the MCP `get_capsule` tool returns. It can also be dragged out (see §9).
- **Handover…** is v1.1 (see cuts). The button appears disabled with a "Coming soon" tooltip only in beta builds. In release builds it is hidden.

| State | Design |
|---|---|
| Empty list | "Plumb couldn't find distinct systems yet." Explains derivation in one line and offers [Browse Documents]. |
| Empty section within page | Sections with nothing are **omitted**, never shown as "0 decisions" boxes. The one exception is Source of truth, which shows "No clear source of truth: 2 candidates" because absence is itself a finding. |
| Loading | Deterministic sections render instantly. The ○ paragraph streams in. |
| Error | Per-section inline: "Couldn't read `trim_controller.cpp` (permission)". The rest of the page stays intact. |

### 4.4 Decision Explorer

**Purpose:** recover the *why*. Browse every decision the repository records or implies, see what was rejected and why, and check whether the original reasoning still holds.

```
┌ DECISIONS 23 ── [Group: System ▾] [Status: All ▾] [Source: All ▾] ┬───────────────────────────────────┐
│ ENGINE TRIM                                                        │ ◆ Poll trim position at 10Hz      │
│  ◆ Use SmartCraft trim messages      Accepted   ADR-002  Mar 3     │ Accepted · 14 Mar 2026 · Engine…  │
│ ▌◆ Poll at 10Hz (not events)         Accepted ⚠ INVESTIG… Mar 14   │ Source ◐ CAN_ARCH_INVESTIGATION §5│
│  ◆ Keep control indep. of gateway    Accepted   commit 9e1f   Apr 2│                                   │
│ STORAGE                                                            │ QUESTION                          │
│  ◆ Use SQLite for index              Accepted   ADR-004 ● Nov 10   │ How should we get trim position?  │
│  ◆ PostgreSQL                        Rejected   ADR-004 ● Nov 10   │                                   │
│ PROTOCOL                                                           │ OPTIONS CONSIDERED                │
│  ◆ CAN event subscriptions           Deferred → Idea ✧             │  ● Periodic polling      CHOSEN   │
│                                                                    │  ○ Event subscriptions   Deferred │
│                                                                    │  ○ Hybrid                Rejected │
│                                                                    │                                   │
│                                                                    │ REASONING                         │
│                                                                    │ "Hardware support for             │
│                                                                    │  subscriptions not established."  │
│                                                                    │                  — §5, para 2     │
│                                                                    │ ASSUMPTIONS                       │
│                                                                    │  ⚠ "no subscription support"      │
│                                                                    │    New: capture_20261110.md shows │
│                                                                    │    a subscription frame ○         │
│                                                                    │    → Reasoning may no longer hold │
│                                                                    │ IMPLEMENTED IN                    │
│                                                                    │  can_monitor.cpp  poll_loop() ●   │
│                                                                    │ TIMELINE  Proposed Mar 2 → Accepted│
│                                                                    │  Mar 14 → (Revisit?) Nov 10       │
└────────────────────────────────────────────────────────────────────┴───────────────────────────────────┘
```

- **Statuses:** Proposed, Accepted, Rejected, Superseded, Reversed, Deferred. A Deferred or Rejected *option* links to its Idea in the Idea Registry, so the two features share one object model.
- **Where decisions come from, shown by grade:**
  - ● ADRs (parsed)
  - ● `register_decision` calls from agents (observed as "agent says")
  - ◐ commit messages matching decision patterns ("switch to", "revert", "instead of")
  - ○ decision language inside investigations and plans
- **"Reasoning still valid?"** surfaces ⚠ when an assumption's evidence changed. This is a Hypothesis unless the assumption references a concrete artifact that changed, in which case it's Inferred.
- **Déjà vu warning:** when an agent's MCP or API call (a proposal or decision registration) semantically matches a Rejected or Deferred option, the agent receives the original reasoning in the tool response. The user sees a ⌬ item in Inbox: "Codex proposed *event subscriptions*, previously deferred on 14 Mar because hardware support wasn't established. Plumb showed it the reasoning." It never blocks; it informs.
- **Decision tree view** (a toggle in the detail pane, v1 shows the simple form above): question → options → chosen, with rejected branches greyed and linked to their reasoning. A graphical tree of chained decisions is v1.1.

| State | Design |
|---|---|
| Empty | "No recorded decisions found." Then a tip: "Agents can register decisions through Plumb's MCP tools; ADR files are recognised automatically." Never "Add a decision": that would be upkeep. |
| Loading | List of ● decisions first. ○ decisions appear in a "Possible decisions" sub-group as analysis completes. |
| Error | Source doc unreadable: the decision row stays with a strikethrough source chip and "source missing since a83f21d". That is a finding in its own right. |

### 4.5 Idea Registry

**Purpose:** "What good ideas have we discussed but never implemented?" This is the memory for roads not taken.

```
┌ IDEAS 14 ───────────── [Status ▾] [System ▾] [Sort: Revisit first ▾] ┬──────────────────────────────┐
│ REVISIT CONDITION POSSIBLY MET                                         │ ✧ Replace polling with CAN   │
│ ▌✧ Replace polling with CAN event subs   Deferred   Engine Trim  ·met? │   event subscriptions        │
│ DEFERRED                                                               │ Deferred since 14 Mar 2026   │
│  ✧ Trim presets per hull                 Deferred   Engine Trim        │ Origin ◐ CAN_ARCH_INVEST §5  │
│ PROPOSED                                                               │ Original reasoning:          │
│  ✧ Telemetry processing service          Proposed   Telemetry          │  "Reduce unnecessary bus     │
│ ABANDONED (no activity > 90 days)                                      │   traffic."                  │
│  ✧ BLE mesh relay                        Abandoned◐ BLE                │ Alternatives: polling (chosen)│
│ REJECTED                                                               │  · hybrid (rejected)         │
│  ✧ PostgreSQL index                      Rejected   Storage            │ Why deferred: hardware       │
│ IMPLEMENTED                                                            │  support not established.    │
│  ✧ Packet decoder v2                     Implemented● CAN              │ Related code can_monitor.cpp │
│                                                                        │ Revisit when: "hardware      │
│                                                                        │  captures demonstrate        │
│                                                                        │  subscription support"       │
│                                                                        │  ○ capture_20261110.md may   │
│                                                                        │  satisfy this (13 Nov) ›     │
│                                                                        │ [Still deferred] [Reopen →   │
│                                                                        │  copy as agent task]         │
└────────────────────────────────────────────────────────────────────────┴──────────────────────────────┘
```

- **Lifecycle:** Proposed → Exploring → Deferred, Rejected, Abandoned or Implemented. *Abandoned* is inferred (◐ no activity for more than 90 days, investigation never linked) and never asserted by AI alone. *Implemented* requires code evidence.
- **Revisit conditions** are watched. When new evidence plausibly meets one, the idea floats to the top and creates one Inbox item. **Rejected: a kanban board.** Dragging cards between columns implies manual upkeep, which is exactly what we promised to avoid. A list grouped by status communicates the same thing.
- "Reopen → copy as agent task" copies a ready-to-paste agent brief: the idea, the original reasoning, the alternatives, the evidence that changed and the related code.

| State | Design |
|---|---|
| Empty | "No ideas found yet. Plumb looks for proposals, alternatives and deferred work in investigations, plans and ADRs." |
| Loading | Ideas are mostly ○/◐ extractions, so they show a progress strip ("Reading 31 investigations… 12 done") with rows appearing live. |
| Error / AI off | Only ● ideas from structured sources remain (ADR "Considered options", checklists in Plans, `register_decision` alternatives), plus a note that AI extraction finds more. The screen is still useful. |

### 4.6 Documents (Knowledge Cards and list)

**Purpose:** the inventory. It makes 148 files scannable by *meaning*, not filename.

```
┌ DOCUMENTS 148 ── [Cards | List]  Group: [Intent ▾]  Filter: [Authority▾][Freshness▾][Author▾][Branch▾] ┐
│ ARCHITECTURE  9                                                                                       │
│ ┌──────────────────────────┐ ┌──────────────────────────┐ ┌──────────────────────────┐                │
│ │ ENGINE_ARCHITECTURE  ✓   │ │ ARCHITECTURE_NEW         │ │ architecture-final-v2    │                │
│ │ Source of truth          │ │ Superseded ⇢ ENGINE_ARCH │ │ Proposal  ○              │                │
│ │ Engine control flow,     │ │ ─────────────────────────│ │ Event-driven redesign of │                │
│ │ gateway separation…      │ │ (struck title, 60% opac.)│ │ the telemetry path…      │                │
│ │ ⬡ Engine · ⬡ CAN         │ │ ⬡ Engine                 │ │ ⬡ Telemetry              │                │
│ │ ● 3w  ◐ 8 Δ  ✓ 2 Nov     │ │ ● 7mo                    │ │ ● 2d  Claude Code        │                │
│ └──────────────────────────┘ └──────────────────────────┘ └──────────────────────────┘                │
│ INVESTIGATIONS  31   ▸ 9 look abandoned ◐                                                             │
│ ┌ … ┐                                                                                                 │
└───────────────────────────────────────────────────────────────────────────────────────────────────────┘
```

- **Card anatomy** (fixed order so the eye learns it):
  1. Title (the H1, or a humanised filename)
  2. Authority label
  3. Two-line summary: AI ○, or the first paragraph ● when AI is off
  4. System chips
  5. The three clocks as micro-glyphs
  6. Author (human, or an agent glyph)
- **List mode** is a native `Table` with sortable columns: Title, Path, Intent, Authority, Systems, Age, Freshness, Validity, Author, Branch, Words. Users who think in paths get exactly what they want.
- **Space** opens Quick Look of the rendered doc. **Return** opens the Reader. **⌘E** opens it in the editor.
- Grouping options: Intent (default), System, Folder, Authority, Author/agent.
- **Smart collections** in the sidebar are these same groupings pinned and auto-populated. Users can pin a filter ("Investigations by Codex, abandoned") as a collection, but nothing *requires* it.

| State | Design |
|---|---|
| Empty | "No Markdown found in Telltale." Shows the exclusion rules in use (node_modules, .build, vendored) with [Edit exclusions]. |
| Loading | Cards fill in group by group during the first scan; afterwards changes animate in place. |
| Error | Unreadable or binary-disguised file: the card shows a "Couldn't read" state with the reason and stays in the inventory. Inventory is never silently incomplete. |

### 4.7 Reader

**Purpose:** the most beautiful way to read a repository document, and the place where *every* piece of knowledge is grounded. It is a reader, not an editor (see §11, Cuts).

```
┌──────────────────────────────────────────────────────────────────────────────────┬───────────────────┐
│ ┌ This document is SUPERSEDED by ENGINE_ARCHITECTURE.md (since 3 Oct) ──────────┐ │ INSPECTOR         │
│ │ You're reading history.             [Open current version ⌘↓]  [Compare]     │ │ [About|Links|Hist │
│ └────────────────────────────────────────────────────────────────────────────────┘ │  |Findings|Lock]  │
│                                                                                  │                   │
│  TRIM_CONTROL.md                       Source of truth ✓  ·  Architecture       │ ABOUT             │
│  docs/engine/TRIM_CONTROL.md  ·  main  ·  3,120 words  ·  12 min                 │ Created 12 Oct by │
│  AGE ● 3 weeks   FRESHNESS ◐ 3/8 deps changed   VALIDITY ✓ 2 Nov  a83f21d        │ Claude Code       │
│                                                                                  │ (commit 4b1e0c2)  │
│        ┃ 3.2 Position broadcast                                                   │ Informed by:      │
│   ◐ ⟶  ┃ The engine broadcasts trim position at 10Hz using CAN identifier         │ trim_broadcast.cpp│
│  margin┃ 0x1F201. Each frame carries a 16-bit position and a status byte.         │ Records decisions:│
│   pin  ┃                                                                          │ ◆ Poll at 10Hz    │
│        ┃ The controller lives in `trim_controller.cpp`  ← hover: code peek        │ Verified: you,    │
│        ┃ and exposes `TrimController::tick()`.                                    │ 2 Nov, a83f21d    │
│   ●    ┃ See [Calibration](./TRIM_CAL.md#persist)   ← broken anchor, underlined   │ Supersedes:       │
│        ┃                                                                          │ OLD_TRIM.md       │
│        ┃ ```mermaid  (rendered diagram)  ```                                      │                   │
│                                                                                  │ OUTLINE           │
│                                                                                  │ 1 Overview        │
│                                                                                  │ 2 State machine ◐ │
│                                                                                  │ 3 Broadcast   ◐ ● │
│                                                                                  │ 4 Calibration     │
├──────────────────────────────────────────────────────────────────────────────────┴───────────────────┤
│ [Rendered | Source | Changes since verified]           [Show implementation ⌃⌘J] [Verify… ⌘⇧V] [⌘E] │
└──────────────────────────────────────────────────────────────────────────────────────────────────────┘
```

- **Typography:** a generous, comfortable measure (about 70 characters), real headings, and SF Mono for code with syntax highlighting. Kenji owns the scale. Mermaid diagrams must render (implementation is Priya's call), and tables use native styling.
- **The Margin** (signature experience #5): claim and finding pins sit in a left gutter at paragraph level, so you see *which three paragraphs out of thirty need attention*.
- **Hover peeks:**
  - Hovering a code path or symbol shows the referenced lines from the current working tree. If they changed since verification, it shows a mini-diff.
  - Hovering a doc link shows that doc's card.
  - Broken links and anchors get a distinct wavy underline with a ● glyph.
- **Three modes:**
  - Rendered
  - Source (read-only, highlighted, line numbers matching the editor)
  - **Changes since verified**: a rendered diff against the lockfile baseline, falling back to the previous commit. Sections show as Added, Changed or Removed.
- **Superseded / Historical / Working-notes banners** are a safety feature for humans *and* agents: you can never mistake an abandoned investigation for current architecture.
- **Inspector tabs:**
  - **About:** provenance, as in `design.md` §9.2: who, which commit, agent or human, informed by, records decisions, verified, superseded.
  - **Links:** inbound and outbound, with grades.
  - **History:** commits touching this doc, with a semantic summary per commit.
  - **Findings**
  - **Lock:** the verification lockfile, listing verified_against commit, dependencies and hashes, and which have diverged.

| State | Design |
|---|---|
| Empty doc | Renders the empty file honestly with a note "Empty file · created by Cursor 2 d ago" and an "Empty document" ● finding. |
| Loading | Rendered text appears immediately from disk. Inspector sections fill in as the index answers. |
| Error (file deleted since index) | "This file was deleted in commit 7c1d2e0 (2 h ago)." Buttons: [Show last version] [Show what referenced it]. The Reader shows the last version from git with a "Deleted" banner. |
| Error (huge or odd file) | Over 2 MB: Source mode only, with a note. Renders progressively. |

### 4.8 Timeline and the Time Machine

**Two things, deliberately distinct:**

- **Timeline** (sidebar screen): a doc-centric feed of documentation events by day, as in `design.md` §2.B, with semantic summaries, agent bursts collapsed ("Claude Code session 14:02 to 14:40: +3 created, ~2 updated"), and filters by doc, system, author/agent and branch.
- **Time Machine** (mode, ⌘Y, the clock toolbar button): puts the **current screen** into "as of" mode with a scrubber. This is signature experience #3.

```
TIMELINE
┌ TIMELINE ── [All systems ▾] [All authors ▾] [main ▾]   ░░▒▓█▓▒░░▒▓██▓▒░ heatmap (click = jump) ┐
│ THURSDAY 13 NOV                                                                              │
│  ● ENGINE_ARCHITECTURE.md   3 sections changed  · "communication model: polling → events" ○  │
│                             a83f21d · David            [Semantic report] [Diff] [Open]       │
│  ⌬ Claude Code session 14:02–14:40  (+3 created · ~2 updated · −1 deleted)            ▸     │
│      ⚠ IMPLEMENTATION_PLAN.md not updated despite 8 related source files changing ◐         │
│ WEDNESDAY 12 NOV                                                                             │
│  ✚ SMARTCRAFT.md            Created · Working notes ○ · Codex                                │
│  ◆ ADR-004 SQLite           Decision recorded                                                │
└──────────────────────────────────────────────────────────────────────────────────────────────┘
```

**Semantic Change Report view** (opened from any Timeline event, the History tab, or Inbox "Significant change"):

```
┌ ENGINE_ARCHITECTURE.md · a83f21d vs 3c9e1a2 · 12 changes ──────────── [Concepts | Sections | Lines] ┐
│ STRUCTURE ●  (deterministic)                                                                          │
│   + §6 Telemetry service (new section)     − §4.3 Legacy gateway (removed)    ~ §3 rewritten 78%       │
│   + 2 new code references   − 1 link removed (OLD_GATEWAY.md)                                          │
│ CONCEPTS ○  (AI hypothesis · on-device · 13 Nov 11:40)                                                │
│  ADDED    New subsystem: an independent telemetry processing service.            §6 ¶1   [before|after]│
│  CHANGED  Communication model: previously polling; now event-driven.              §3 ¶2   [before|after]│
│  REMOVED  Deprecated component: legacy telemetry gateway removed.                 §4.3    [before|after]│
│ KNOCK-ON ◐                                                                                            │
│   3 documents still describe polling: CAN_PROTOCOL §2, TRIM_CONTROL §3.2, README §Arch     [Review →] │
│   Decision "Poll at 10Hz" may be reversed by this change ○                                [Open ◆]    │
└───────────────────────────────────────────────────────────────────────────────────────────────────────┘
```

- The three tabs (Concepts, Sections, Lines) are three zoom levels of the same change. Sections and Lines are fully deterministic. Concepts is ○ and absent when AI is off, and the view still works.
- **KNOCK-ON** is the gold here: it links the semantic change to the impact map, which turns a diff into an action.

| State | Design |
|---|---|
| Empty Timeline | "No documentation history yet." If the repo has commits but no docs: "312 commits, none touched docs." |
| Loading (history backfill) | The scrubber and heatmap fill left to right as git history indexes ("Reading history: 1,204 / 2,314 commits"). Recent days are usable immediately. |
| Error | Shallow clone: a banner says "History starts at 1 Sep (shallow clone)" with a [How to fetch full history] link. |

### 4.9 Map (Knowledge Map)

**Purpose:** see relationships and impact. **The Map is a lens, not a destination.** It always opens *focused* on something (the current system, doc or file) with one to two hops, never as a whole-repo hairball.

```
┌ MAP · focused on Engine Trim ── Layers: [Docs✓][Code✓][Decisions✓][Ideas ][Commits ]  Edges: [●✓][◐✓][○ ] ┐
│                                                                                                          │
│              OLD_TRIM.md ┄┄supersedes┄┄▶ TRIM_CONTROL.md ✓ ─────documents────▶ trim_controller.cpp       │
│                                            │        ╲                                │                    │
│                                            │         ╲ · · related (◐ same module)   │ implements          │
│                                  references│          ╲                              ▼                    │
│                                            ▼           TRIM_ARCHITECTURE.md   ◆ Poll at 10Hz              │
│                                     CAN_PROTOCOL.md   ⇄ conflicts (1 claim)                               │
│                                                                                                          │
│  [Focus ⌘↩] [Expand +1 hop] [Islands] [Impact: what if… ]                          ◐ dotted ● solid ○ dash│
└──────────────────────────────────────────────────────────────────────────────────────────────────────────┘
```

- **Layout is stable and deterministic**, a layered left-to-right flow (docs → code → decisions), not jiggling physics. Node positions are remembered per focus, so the map becomes spatial memory.
- **Edge style follows the grade grammar**, and ○ edges are hidden by default. You opt into hypotheses.
- **Islands mode** highlights connected components with no path to the README, the main docs or any code (`ideas.more.md` §11): "4 islands: 17 docs no one links to and that link to nothing."
- **Impact mode** ("What if we remove or rename X?", the v1 subset of simulations): pick a file, symbol or system, and affected nodes glow in rings by confidence: direct ●, structural ◐, semantic ○. A side list shows every affected doc and paragraph. Export it as a checklist.
- Rendering and performance are Priya's. I require 60 fps pan and zoom for up to 300 visible nodes, and the list is the accessible equivalent of the graph.

| State | Design |
|---|---|
| Empty | "Nothing connected to this yet." It offers the neighbours by folder (◐) as a starting point. |
| Loading | Focus node first, then neighbours animate out from it. |
| Error | Too many nodes: auto-collapses into clusters with counts ("+42 docs in /notes") instead of failing. |

### 4.10 Health: Findings, Conflicts, Quality Report

#### Findings

**Purpose:** the full ledger of what's wrong or suspicious. The Inbox is the *queue*; Findings is the *archive and filter*.

```
┌ FINDINGS 19 ─ [State: Open ▾] [Grade ▾] [Type ▾] [System ▾] [Severity ▾] ───── group by: Type ▾ ┐
│ REFERENCES DELETED CODE  3                                                                     │
│  ● High  ENGINE_ARCHITECTURE.md → engine_gateway.cpp (deleted 7c1d2e0)          Confirmed      │
│  ● Med   SETUP.md → scripts/flash.sh (deleted)                                   Confirmed      │
│ CLAIM MAY BE STALE  4                                                                          │
│  ◐ Med   TRIM_CONTROL §3.2 "10Hz" — trim_broadcast.cpp changed since verified    Suspected      │
│ POSSIBLE DUPLICATES  2   ·  BROKEN LINKS 7  ·  ORPHANS 12 (Low)  ·  PLANS LIKELY COMPLETE 4      │
│ ─ Show: [✓ Open] [ Historical] [ Intentional] [ Dismissed] [ Verified] [ Resolved]             │
└────────────────────────────────────────────────────────────────────────────────────────────────┘
```

#### Conflicts and Authority

**Purpose:** where the repo disagrees with itself, and where there's no clear source of truth. This is critical because it stops agents trusting outdated knowledge.

```
┌ CONFLICTS 2 ───────────────────────────────────────────────────────────────────────────────────┐
│ ⇄ Setup has 3 competing guides                                                                 │
│   INSTALL.md (README links it, ● 14 inbound)  ·  SETUP.md (newest)  ·  docs/setup-old.md       │
│   Disagreement ◐: different Node versions (18 vs 20); package.json says 20 ●                  │
│   ┌ INSTALL.md §2 ───────────────┬ SETUP.md §1 ────────────────┬ package.json ──────┐         │
│   │ "Requires Node 18"           │ "Requires Node 20"          │ "engines": ">=20"  │         │
│   └──────────────────────────────┴─────────────────────────────┴────────────────────┘         │
│   Suggested source of truth: SETUP.md (agrees with package.json ●, newest ●)                    │
│   [Make SETUP.md source of truth]  [Mark INSTALL.md superseded]  [Both are fine]  [Open both ⌥]│
└────────────────────────────────────────────────────────────────────────────────────────────────┘
```

- **"Make source of truth"** and **"Mark superseded"** write *local annotations only*. They change what agents get via MCP and the API immediately. If the repo itself declares authority (frontmatter `status:`, an ADR's "Superseded by"), the repo wins, and the app shows the annotation as overridden.
- The explicit **AGENTS.md vs CLAUDE.md vs architecture** conflicts get top priority: those files actively steer every future agent session.

#### Documentation Quality Report

**Purpose:** a repository-level report that holds up in a code review or a due-diligence meeting. Every number is explainable. Exportable as PDF and Markdown.

```
┌ QUALITY REPORT · Telltale · main @ a83f21d · 13 Nov 2026 ──────────────── [Export PDF] [Export MD] ┐
│  OVERALL  74   ▲3 vs last week        "Good coverage, weak authority."                             │
│                                                                                                    │
│  Discoverability   ███████░░░  72  ◐  81% of docs reachable from README in ≤3 links; 12 orphans  › │
│  Coverage          ██████░░░░  63  ◐  8 of 11 systems have ≥1 current doc; Trim calib. has 0     › │
│  Consistency       ████████░░  81  ◐○ 2 conflicts; 1 claim disagreement                          › │
│  Traceability      █████░░░░░  52  ●  47% of code references resolve; 9 docs cite no code        › │
│  Completeness      ███████░░░  70  ○  Setup lacks prerequisites; 3 guides lack examples          › │
│  Maintainability   ████████░░  78  ●  Median doc 1.2k words; 4 docs >10k words; 31 investig.     › │
│  Authority         ████░░░░░░  44  ●◐ 4 of 9 areas lack a clear source of truth                  › │
│                                                                                                    │
│  Expand any row → definition, formula, inputs, every contributing document, trend sparkline.       │
│  AI-assisted metrics (○) are excluded from OVERALL when AI is off, and the report says so.        │
└────────────────────────────────────────────────────────────────────────────────────────────────────┘
```

- **Every metric has a published, deterministic definition** in a "How we measure" expander. Where AI contributes (Completeness, part of Consistency), the row is graded ○ and can be excluded with one toggle. **Rejected: an opaque single health number.** OVERALL exists, but only as an equal-weighted mean of visible rows, one click from its derivation.
- The report is also available as an App Intent and an HTTP endpoint (CI can post it), and as a stored snapshot so trends exist.

| State (Health, all) | Design |
|---|---|
| Empty Findings | "No open findings." Then "19 checks ran 4 min ago" with the list of checks, so empty reads as healthy rather than broken. |
| Loading | Deterministic checks first, which takes seconds. ○ checks append with a "Hypotheses still running" footer. |
| Error | A check failed to run (for example, a code parser for one language): the row says "Couldn't check Kotlin references: parser unavailable" and that dimension is marked partial. |

### 4.11 Agents

**Purpose:** see what coding agents did to the repo's knowledge, whether they followed the documentation contract, and what they're doing right now across branches and worktrees.

```
┌ AGENTS ── [Sessions | Unmerged knowledge | Contract | Connections] ───────────────────────────────┐
│ ● LIVE  Claude Code · worktree agent-can · started 14:02 · 2 docs touched · used MCP 9×             │
│                                                                                                     │
│ SESSIONS                                                                                            │
│ ┌ Claude Code · 13 Nov 14:02–14:40 · main ─────────────────────────────────────────── Receipt ▾ ┐ │
│ │  +3 created  ~2 updated  −1 deleted   ·  12 source files changed                                │ │
│ │  Read before writing: ✓ TRIM_CONTROL.md (source of truth)  ✓ capsule: Engine Trim               │ │
│ │  Registered: ◆ "Keep control independent of gateway"                                            │ │
│ │  Said it updated CAN_PROTOCOL.md → git confirms ●                                               │ │
│ │  ⚠ IMPLEMENTATION_PLAN.md not updated despite 8 related source files changing ◐                 │ │
│ │  ⚠ Could not verify: "retry limit is 3" (reported by agent)                                     │ │
│ │  [Open in Inbox] [Semantic report for session] [Copy summary]                                   │ │
│ └─────────────────────────────────────────────────────────────────────────────────────────────────┘ │
│ ┌ Codex · 12 Nov 09:10–09:55 · worktree telemetry ─────────────────────────────────── Receipt ▸ ┐ │
└─────────────────────────────────────────────────────────────────────────────────────────────────────┘
```

- **Sessions** come from three sources, graded:
  - ● agent hooks or MCP session ids (an agent identified itself)
  - ◐ inferred from FSEvents bursts plus git author/trailer patterns (`Co-Authored-By: Claude…`)
  - The UI never claims an agent identity it can't evidence.
- **Unmerged knowledge** shows docs created or changed on other branches or worktrees and not yet in main, with conflicts against main's sources of truth (`ideas.md` §3).
- **Contract** shows per-agent adherence over time: how often agents read the source of truth before editing, registered decisions, or left doc debt. It is a trend, not a leaderboard.
- **Connections:** MCP server status, local HTTP API status, connected clients, per-repo access, and hook installation. Setup lives in Settings › Agents & API, linked from here.

| State | Design |
|---|---|
| Empty | "No agent sessions seen yet." One-click **[Connect Claude Code / Codex / Cursor…]** opens a sheet showing the exact config snippet to copy for each tool. Plumb never edits other tools' configs silently. |
| Loading | Session list streams. Receipts compute on expand. |
| Error | MCP server failed to start (port in use): a calm banner with [Retry] [Change port]. |

### 4.12 Search and Ask

**Purpose:** find anything, or ask a question that needs several sources. It is opened from the toolbar field or ⌘K. Return in the palette leads to this full results screen.

```
┌ "engine trim calibration"  [Exact | Ask]  Scope: [Telltale ▾] [main ▾] [Include history ☐] ───────┐
│ SYSTEMS        ⬡ Engine Trim · ⬡ Trim calibration (Proposed ○)                                    │
│ DECISIONS      ◆ Persist calibration in NVRAM?  Deferred                                          │
│ DOCUMENTS      TRIM_CAL.md §2 "…calibration offset is persisted to…"     Proposal                 │
│                TRIM_CONTROL.md §4 "…calibration is not yet…"             Source of truth ✓        │
│ CODE           trim_calibration.cpp · TrimCal::store()                                            │
│ QUESTIONS      ? Is position calibration persisted?  (open, 2 docs disagree)                      │
│ HISTORY        "calibration" first appears 3 Mar in TRIM_NOTES.md (deleted Jun)                  │
└───────────────────────────────────────────────────────────────────────────────────────────────────┘
```

- **Exact** is the default and instant, backed by full-text search over titles, headings, content and symbols (as `design.md` §I specifies). Results are grouped by object type, with authority shown so a Source of truth outranks a Working note.
- **Ask** is a natural-language question. The answer is a short, **fully footnoted** composition, graded ○, with "Sources used" listed and a [Show the query plan] disclosure (which tools ran). Without AI, Ask becomes **Questions**: a gallery of built-in deterministic knowledge questions that need no model:
  - "Implemented but undocumented" (code modules with no doc references)
  - "Docs referencing deleted code"
  - "Assumptions never verified" (decisions whose assumptions have no evidence link)
  - "Plans with all tasks ticked"
  - "What changed in docs last week"
  - "Which docs are authoritative for X"

  These are ● answers, and they're also offered as suggestions when AI is on.
- Search results are draggable, Quick-Lookable and openable in the editor.

| State | Design |
|---|---|
| Empty query | Recent searches, the Questions gallery and recently opened objects |
| No results | "Nothing for 'trim calibrtion'. Did you mean *calibration*?" Then offers [Search all repositories] and [Include history]. |
| Loading | Exact results are synchronous (target under 50 ms). Ask streams with a visible step list ("Searching docs… reading TRIM_CAL.md… checking code…"). |
| Error | Ask with no model: switches to Questions with a one-line reason. Ask with an external provider not consented: "Ask needs a model. On this Mac Apple Intelligence is off. [Use Questions] [Settings…]". It never uploads without consent. |

### 4.13 Settings

Standard `Settings` scene with toolbar tabs.

| Tab | Contents (opinionated defaults) |
|---|---|
| General | Preferred editor (auto-detected list, default = whichever installed of Cursor/VS Code/Zed/Xcode was used most recently, or else ask once); Launch at login (on, needed for the menu bar and live watching); Show menu bar extra (on); Appearance follows the system |
| Repositories | List with watch status, last reconciled time, index size; exclusions (sensible defaults shown, editable); **[Rebuild index]** (the "derived and rebuildable" promise made tangible); [Remove] (deletes the index, never the repo) |
| Intelligence | Apple Intelligence status (Available / Not enabled / Unsupported Mac, with a link to System Settings); toggles per automatic task (classify, summarise, extract ideas/decisions); optional external providers (**off by default**, per-repo consent, a "what will be sent" preview before the first use); "Clear AI cache" |
| Notifications | Master toggle; per-type toggles (Source-of-truth broken, agent session doc debt, déjà vu, revisit condition met); **Daily summary** time (off until the user accepts the one-time offer on day 2) |
| Agents & API | MCP server on/off; local HTTP API on/off, port, token (copy); per-repo agent access (read / read+propose); connect snippets for Claude Code, Codex, Cursor and VS Code; optional git hooks: [Install for this repo] writes only `.git/hooks` and shows exactly what it writes |
| Annotations | Where judgments live (local DB); **[Export annotations to repo…]** writes an explicit, reviewable file the team can commit (opt-in, shown as a diff first); [Import from repo] |
| Advanced | Index location, reconciliation interval, logs, "Reset Plumb" |

---

## 5. The five signature experiences

These are the moments people will demo to each other.

### SE1 · "Understand this repository": the Briefing

The first-run aha and the reason to open an unfamiliar repo in Plumb before anything else.

1. User drops a repo folder on the window, or chooses it.
2. **0–3 s:** the window becomes the Briefing canvas. A plumb line drops from the top with the repo name. The file count starts climbing ("Found 148 documents…") as discovery runs. It is purely deterministic and very fast.
3. **3–15 s:** documents **settle into strata**: small cards drop and stack into labelled bands by intent (Architecture, Specifications, Plans, Investigations, Agent Instructions, Notes). Classification here is heuristic (◐ path, filename, frontmatter, heading patterns). AI refines it later, and cards that change band glide to their new band.
4. **~15 s: the first "aha" card** appears. It is always a concrete, surprising, *deterministic* truth about *their* repo, chosen from a ranked list of templates:
   - "**4 documents claim to describe your architecture.** ENGINE_ARCHITECTURE.md is the likely source of truth: README links it, 14 inbound links, newest. 2 of the others reference deleted code." [See them side by side]
   - Or: "**3 setup guides disagree on the Node version.** package.json says 20."
   - Or: "**31 investigations, 9 never linked anywhere.** Your agents have been busy."
   - Or: "**AGENTS.md and CLAUDE.md give different test commands.**"
5. **15–45 s:** the Briefing assembles as a scrolling single page:
   - **What this project is** (README first paragraph ●, then AI summary ○ when ready)
   - **Its systems** (derived)
   - **Read these first** (top 5 by authority × inbound links × recency, with reading time)
   - **Where decisions live**
   - **What's being worked on now** (recent commits, open plans, active worktrees)
   - **Thin spots** (systems with code but no docs)
   - **Probably abandoned** (◐)
   - **Entry points into the code**
6. **Background:** git history backfills, so the Time Machine becomes available with a quiet "History ready" toast. On-device AI summaries stream into cards.
7. At the bottom: **[Start reading: TRIM_CONTROL.md, 12 min]** and **[Review 7 things that need judgment]**.
8. The Briefing stays available as "Understand this repository" from the repo menu and regenerates on demand. It can be **exported as Markdown** (a handover document for a teammate).

### SE2 · Morning Review: Inbox triage at the speed of thought

1. 9:00, the daily summary notification arrives: "Telltale: 5 things need judgment. 9 resolved themselves." Click it.
2. The Inbox opens with the first card focused. The card shows the claim, the evidence side by side, the grade and the suggested action.
3. **One key per decision:**
   - `C` confirms (real problem; it moves to Findings as Confirmed, to fix in your editor)
   - `V` marks verified fine (records the lockfile baseline, the item vanishes with a seal flourish)
   - `H` historical (documents the past on purpose)
   - `E` intentional exception (one optional line of reason, scoped with a ⌥ shortcut)
   - `X` dismiss
   - `⌘E` open in editor at the exact line
4. After each key the next card slides in. Undo is ⌘Z, always. A tiny progress dot row at the top shows 5 → 4 → 3…
5. **Batch:** ⇧↓ selects several similar items ("12 orphans in /notes") and one key judges them all, with a 3-second undo toast.
6. Done: the plumb bob settles. "In plumb. 5 judged in 48 seconds."

### SE3 · The Time Machine scrubber

1. On any screen (the Engine Trim page, say) press **⌘Y**. The window chrome gains a warm-tinted glass bar at the bottom (Kenji will choose the tint, and a non-colour cue is required).
2. The scrubber shows the repo's life: a density ribbon of doc activity, with **knowledge events** as marks above it (◆ decisions, ⇢ supersessions, ✚ doc births, ✕ deletions, ⌬ agent sessions).
3. Drag left. The *current screen* re-renders **as of that commit**:
   - Docs that didn't exist fade out.
   - Superseded docs regain their old authority.
   - The Source-of-truth card changes ("In February, the source of truth was OLD_TRIM.md").
   - Decisions not yet made ghost out.
   - The headline reads "14 Feb 2026 · commit 3c9e1a2 · 'Add trim state machine'".
4. `⇧←/→` jumps between knowledge events. `←/→` steps commits. Typing a date or hash in the palette jumps straight there.
5. Hold **Space** to compare: a split shows *then* versus *now* for the current object, with a Semantic Change Report between them.
6. **Honesty rule:** deterministic facts are reconstructed exactly at that commit (files, links, frontmatter authority, ADR status). AI-derived things show the analysis cached for *that content hash* if one exists, otherwise "○ analysed with today's model". The app never fakes historical AI belief.
7. **Esc** (or "Return to Now") snaps everything back with a single smooth transition.

### SE4 · The Thread: "Show me its implementation / Show me its documentation"

The two directions are equally easy, using one shortcut and one gesture.

1. In the Reader, put the cursor in §3.2 and press **⌃⌘J** (a nod to Xcode's Jump to Definition).
2. The window splits. The right pane shows the **implementation thread** for *that section*: the ranked files and symbols it documents, each with a grade (● explicit reference, ◐ same module, ○ semantic), code peeks with the relevant lines highlighted and "changed since verified" diffs.
3. Click a symbol and the left pane scrolls to every paragraph that discusses it, with glowing margin pins.
4. **The reverse:** drag `trim_controller.cpp` from Finder, Xcode or VS Code onto Plumb's Dock icon or window, or use the Service "Show Documentation in Plumb" (§9). You get the **documentation thread** for the file: every doc and paragraph about it, ranked by authority, plus decisions and ideas that touch it.
5. From either side, ⌘E opens the exact line in your editor.

### SE5 · The Margin: evidence-backed claims, and the Verify seal

1. Reading TRIM_CONTROL.md, the user sees pins in the left margin. Two paragraphs carry a ◐ pin and one a ● pin.
2. Click the ◐ pin next to "broadcasts trim position at 10Hz". The **evidence card** unfolds inline below the paragraph, not in a modal:
   ```
   ┌ CLAIM  "Trim position broadcasts at 10Hz on 0x1F201"                     ◐ Suspected ┐
   │ SUPPORTED BY  trim_broadcast.cpp:42 ●   capture_20261110.md ●   commit a83f21d ●     │
   │ WHAT CHANGED  trim_broadcast.cpp changed in 9f0e2b1 (yesterday):                      │
   │               - kBroadcastHz = 10;   + kBroadcastHz = config.trimHz; ◐                │
   │ AI READ ○     Rate is now configurable; default in engine_config.yaml is 20.          │
   │ [V Still true] [C It's wrong now] [H Describes v1] [⌘E Open code] [⌃⌘J Thread]       │
   └───────────────────────────────────────────────────────────────────────────────────────┘
   ```
3. The user checks, updates the doc in Cursor (⌘E), comes back, and the claim re-evaluates on save. Then they press **Verify… (⌘⇧V)** for the whole doc.
4. The **Verify sheet** lists the dependencies that will be locked (paths plus content hashes at HEAD) and the commit, with an optional note. Confirm.
5. A **seal stamps** onto the document header ("✓ Verified 13 Nov · a83f21d · by you"), with a light haptic on Force Touch trackpads. Every ◐ pin in the doc resets to calm. From now on, freshness measures distance from *this* moment. The lockfile lives in the app DB, as `ideas.more.md` §8 specifies.

*v1 scope:* claims are (a) **anchored statements**, meaning paragraphs that reference code, identifiers, numbers or config keys, found deterministically ◐, plus (b) on-demand AI extraction per document ("Find claims in this document" ○). Repo-wide automatic claim extraction is v1.1.

---

## 6. First run and onboarding: under 60 seconds to aha

| t | What happens | Design notes |
|---|---|---|
| 0 s | App launches for the first time | No splash, no account, no tour. A single Liquid Glass panel over a soft animated plumb line: **"Plumb keeps your repository's knowledge true."** Below that, a large drop zone ("Drop a repository folder here") with [Choose Repository…] (⌘O). Footer: "Nothing leaves this Mac unless you say so." |
| 3–8 s | User drops or chooses the folder | Sandbox: the user grants access via the open panel or drag, and the app keeps a security-scoped bookmark (Priya). If the folder isn't a git repo: "No git history here. Plumb works, but Timeline and Time Machine need git." It continues anyway. |
| 8 s | Briefing canvas starts (SE1) | Discovery count ticks, cards drop into strata |
| ~20 s | **The aha card** | Always deterministic, never waits on AI. Target: **first aha within 30 s for a 500-doc repo on Apple silicon** (Priya to confirm the budget). |
| 20–45 s | The Briefing assembles | "Read these first", Systems, "Needs judgment (7)" |
| ~45 s | Two gentle, dismissible offers appear at the bottom, never as modals | ① "Keep Plumb in the menu bar to watch Telltale?" [Yes] (enables launch at login). ② "Connect your coding agent so it reads the source of truth first?" [Show me] |
| 60 s | User clicks "Read these first #1" or "Review 7" | They're in. |
| Day 2 | First morning after: one offer | "Want a daily summary at 9:00?" [Yes] [Not now]. Notification permission is requested *here*, at the moment of value, not on launch. |

**The first scan must be gorgeous:**

- Cards drop into strata with a subtle spring; they're grouped, so the motion reads as organisation rather than chaos.
- The counter uses monospaced digits.
- The plumb line sways once and settles when the deterministic pass completes.
- AI-refined cards gently re-home.
- All motion collapses to crossfades under Reduce Motion.
- Big repos (more than 5k docs) show strata *proportionally* with counts rather than individual cards.
- The scan is always cancellable, and partial results are useful.

**Explicitly not in onboarding:** sign-up, feature tour carousels, permission prompts on launch, an "import settings" step, asking the user to classify anything.

---

## 7. Keyboard-first design

### 7.1 Command palette (⌘K, with ⇧⌘P as an alias for VS Code people)

```
┌───────────────────────────────────────────────────────────────┐
│ 🔍  trim                                                       │
├───────────────────────────────────────────────────────────────┤
│ SYSTEMS      ⬡ Engine Trim                              ↩     │
│ DOCUMENTS    TRIM_CONTROL.md        Source of truth  docs/en…  │
│              TRIM_ARCHITECTURE.md   Current                    │
│ DECISIONS    ◆ Poll trim at 10Hz                               │
│ COMMANDS     > Show implementation of TRIM_CONTROL.md   ⌃⌘J    │
│              > Copy agent capsule: Engine Trim           ⇧⌘C   │
│ ─────────────────────────────────────────────────────────────  │
│ ↩ open  ⌘↩ open in new tab  ⌥↩ pop-out  ⌘E editor  ␣ peek      │
└───────────────────────────────────────────────────────────────┘
```

**Prefixes** (shown as hints when the field is empty):

| Prefix | Scope | Example |
|---|---|---|
| *(none)* | Everything, ranked | `trim` |
| `>` | Commands | `> rebuild index` |
| `/` | Documents by path | `/docs/engine` |
| `#` | Systems | `#trim` |
| `◆` or `!d` | Decisions | `!d sqlite` |
| `!` | Findings | `! broken` |
| `?` | Ask a question (AI) or Questions (no AI) | `? what's undocumented` |
| `@` | Time: date, commit hash, tag, or relative | `@feb 14`, `@a83f21d`, `@v1.2`, `@last week` |
| `~` | Switch repository | `~telemetry` |

Every menu command is in the palette with its shortcut shown, so the palette is how users learn the shortcuts.

### 7.2 Full shortcut map

**Global and navigation**

| Shortcut | Action |
|---|---|
| ⌘K / ⇧⌘P | Command palette |
| ⇧⌘O | Open Quickly (documents and systems, fuzzy) |
| ⌘F | Find in current view or document |
| ⇧⌘F | Search repository (full results screen) |
| ⌘1 | Overview |
| ⌘2 | Inbox |
| ⌘3 | Systems |
| ⌘4 | Decisions |
| ⌘5 | Ideas |
| ⌘6 | Documents |
| ⌘7 | Timeline |
| ⌘8 | Agents |
| ⌘9 | Findings |
| ⌘0 | Map (focused on the current object) |
| ⌘[ / ⌘] | Back / Forward |
| ⌘↑ | Up to parent (paragraph → doc → system) |
| ⌃⌘S | Toggle sidebar (system standard) |
| ⌥⌘I | Toggle inspector |
| ⌘O | Add or open repository |
| ⌘T / ⌘N | New tab / new window |
| ⌘W | Close tab |
| ⌃⇥ | Next tab |
| ⇧⌘B | Lens: switch branch or worktree |
| ⌘Y | Time Machine on/off |
| ⌘, | Settings |
| ⌘R | Reconcile now (force rescan of this repo) |

**Lists (Inbox, Findings, Documents, Decisions, Ideas)**

| Shortcut | Action |
|---|---|
| ↑ ↓ / J K | Move selection |
| ⇧↑ ⇧↓ | Extend selection |
| ↩ | Open |
| ␣ | Quick Look |
| ⌘E | Open in preferred editor |
| ⌥⌘E | Open in… (choose editor) |
| ⌘C | Copy link (`plumb://` plus git permalink if a remote exists) |
| ⇧⌘C | Copy as agent context (doc excerpt or system capsule) |

**Triage** (single keys; active when a finding or inbox card is focused, and shown as key caps on the card buttons)

| Key | State applied |
|---|---|
| C | Confirmed |
| V | Verified correct (records the lockfile) |
| H | Historical |
| E | Intentional exception (reason field focuses; ↩ to save) |
| ⌥E | Intentional, scoped to the whole document |
| ⇧⌥E | Intentional, scoped to this rule for docs like this |
| X / ⌫ | Dismiss |
| S | Back to Suspected (reopen) |
| ? | Why: expand the evidence and derivation |
| ⌘Z / ⇧⌘Z | Undo / Redo (always available, unlimited within the session) |

**Reader**

| Shortcut | Action |
|---|---|
| ⌥⌘1 / ⌥⌘2 / ⌥⌘3 | Rendered / Source / Changes since verified |
| ⌃⌘J | The Thread: show implementation (or documentation, from code) |
| ⇧⌘V | Verify document… |
| ⌘↓ | Go to the successor (when Superseded) |
| ⌥⌘H | History for this document |
| ⌥⌘D | Compare with… (version picker) |
| ⌘L | Next margin pin |
| ⇧⌘L | Previous margin pin |
| ⌘+ / ⌘− / ⌘0 | Text size (Reader only; ⌘0 here overrides Map since Map isn't visible) |

**Time Machine**

| Shortcut | Action |
|---|---|
| ← / → | Previous / next commit touching docs |
| ⇧← / ⇧→ | Previous / next knowledge event |
| ⌥← / ⌥→ | Previous / next day |
| hold ␣ | Then-versus-now compare |
| ↩ | Pin this moment (open a new tab as of that commit) |
| Esc | Return to now |

**Map**

| Shortcut | Action |
|---|---|
| ⌘↩ | Focus selected node |
| + / − | Expand / contract hops |
| ⌥I | Islands mode |
| ⌥M | Impact mode |
| ⌘⌥+ / ⌘⌥− | Zoom |
| Tab | Cycle through nodes in reading order (the accessible path) |

Everything is reachable with Full Keyboard Access and VoiceOver. The Map has a list equivalent, and grade glyphs have spoken labels ("Observed", "AI hypothesis").

---

## 8. Finding states: triage with minimal effort

### 8.1 State model

```
                 (deterministic check)                    (AI or heuristic)
                        │                                        │
                        ▼                                        ▼
                  ┌──────────┐   C    ┌───────────┐       ┌───────────┐
                  │CONFIRMED │◀───────│ SUSPECTED │◀──────│ (new ○/◐) │
                  └────┬─────┘        └─┬───┬───┬─┘       └───────────┘
       condition gone  │                │V  │H  │E      X
       (auto)          ▼                ▼   ▼   ▼       ▼
                  ┌──────────┐   ┌────────┐┌──────────┐┌───────────┐┌──────────┐
                  │ RESOLVED │   │VERIFIED││HISTORICAL││INTENTIONAL││DISMISSED │
                  │ (system) │   │(lock)  ││          ││ EXCEPTION ││          │
                  └──────────┘   └────────┘└──────────┘└───────────┘└──────────┘
                        ▲   evidence materially changes → REOPENED (back to Suspected, badge "evidence changed")
```

| State | Who sets it | Meaning | Re-surfaces when |
|---|---|---|---|
| **Suspected** | System (default for ◐/○) | Might be a problem | n/a |
| **Confirmed** | System (default for ● checks such as broken links and deleted refs) or user `C` | Real problem, to fix | Leaves automatically when fixed |
| **Resolved** | System only | The condition no longer holds | Never (history only) |
| **Verified correct** | User `V` | A human checked; records a lockfile baseline | Any locked dependency's hash changes |
| **Historical** | User `H` | Intentionally describes the past | Never for this rule; the doc gets the Historical authority label |
| **Intentional exception** | User `E` (+ optional reason) | Deliberate, e.g. intentional duplicate for offline use | Only if the evidence fingerprint changes |
| **Dismissed** | User `X` | Not a problem / noise | Only if the evidence fingerprint changes materially |

### 8.2 Principles that keep effort near zero

1. **Deterministic issues skip "Suspected".** A broken link is Confirmed on arrival. The human doesn't need to agree that a file is missing.
2. **Most things resolve themselves.** Fix the link in your editor and the finding leaves. That gets celebrated quietly ("9 resolved themselves this week").
3. **One key, no dialogs.** The only state that ever asks for text is Intentional, and the reason is optional.
4. **Scope escalation instead of repetition.** ⌥ and ⇧⌥ modifiers apply a judgment to the whole doc or to docs like this ("Don't flag CHANGELOG-style docs as stale"). This is how the app "learns" as `ideas.md` §10 asks: explicit, inspectable rules rather than opaque training. Rules are listed and revocable in the inspector.
5. **Evidence fingerprints.** Every finding stores a hash of its evidence. A Dismissed or Intentional finding only comes back if that fingerprint changes, and then it says "Reopened: evidence changed" with the diff. No nagging.
6. **Batch by kind.** Inbox groups identical finding types ("12 orphans in /notes"), so one judgment covers all of them.
7. **Suggest, never act.** The suggested action is always visible ("Mark V2 as superseding?"), but nothing auto-applies, and nothing ever touches repo files.
8. **Judgments are local annotations**, exportable to the repo by explicit choice (Settings › Annotations). Agents see judged state via MCP and the API, so a Dismissed finding is never served to an agent as a problem.

---

## 9. Deep system integration

| Surface | Design | Notes |
|---|---|---|
| **Menu bar extra** | See §9.1 | `MenuBarExtra` with window style; requires launch at login (`SMAppService`) |
| **Control (macOS 26)** | Optional "Plumb status" control for Control Center or the menu bar, for users who prefer the system's controls area: shows state and opens the popover | `ControlWidget` is available on macOS 26 per Apple's WidgetKit docs (verify the exact affordances on Mac) |
| **Notifications** | Few and meaningful. Types: ① a source of truth now references deleted code; ② an agent session ended with doc debt; ③ déjà vu (an agent proposed a previously rejected idea); ④ a revisit condition may be met; ⑤ the daily summary. Never per-finding. Grouped per repo (thread id). Actions: [Review] [Open in Editor] [Snooze today]. | `UserNotifications` with categories and actions. Permission is requested on day 2 (§6). Respects Focus. |
| **Daily summary** | One notification at the chosen time plus the same content as a card at the top of the menu bar popover and Overview. Copy: "Telltale · In plumb · 6 docs changed, 2 agent sessions, 1 new conflict, 9 resolved. 3 need you." | Generated deterministically. An optional ○ one-liner ("Mostly telemetry work") is labelled. |
| **Spotlight** | Systems, Decisions, Ideas and Documents are indexed, so ⌘Space "Engine Trim" opens the System page. Results show the authority label in the description. | Core Spotlight / App Intents `IndexedEntity` (Priya to confirm the approach). Only metadata and summaries are indexed, not full content of private repos (privacy default; full content can be a setting). |
| **Spotlight actions (Tahoe)** | App Intents surface as Spotlight actions, which users can bind to Quick Keys: "Check repository health", "Search Plumb for…", "Open system…", "Copy agent capsule for…" | Tahoe Spotlight runs App Intents actions with parameters. Quick Keys are user-assigned, so we can't preset them (verified via Apple newsroom and press coverage). |
| **App Intents / Shortcuts** | Entities: Repository, Document, System, Decision, Finding. Intents: OpenSystem, SearchKnowledge, GetRepositoryHealth (returns structured counts), ListFindings(filter), GetAgentCapsule(system) (returns text or file), ExportQualityReport, ReconcileRepository. **Mutating intents** (VerifyDocument, SetFindingState) require confirmation and only touch local annotations. | `AppShortcutsProvider` with a few phrases ("Check Telltale's docs in Plumb") |
| **Widgets** | Small: repo state glyph, state word, "needs you" count. Medium: up to 4 repos with state. Large: today's summary plus the top 3 inbox items with an [Open Inbox] button. | WidgetKit desktop and Notification Center widgets, interactive buttons via App Intents |
| **Quick Look** | A preview extension renders `.md` files in Finder with Plumb's beautiful typography. If the file belongs to an indexed repo, a slim header shows its authority label ("Superseded → ENGINE_ARCHITECTURE.md"). | Quick Look preview extension (`QLPreviewingController`) reading from a shared container (Priya). Thumbnails are cut from v1. |
| **Services** | "Show Documentation in Plumb" (selected text: a symbol name or path, or a file in Finder); "Show Implementation in Plumb" (selected doc file); "Search Plumb" (selected text) | `NSServices` in Info.plist plus a services provider. Works from Xcode, Terminal, Finder and browsers. |
| **Drag and drop** | **In:** a folder onto the Dock icon or window adds a repo; a source file onto the window opens its documentation thread (SE4); a `.md` file opens the Reader. **Out:** a document card drags as its file URL (dropping into a Claude Code terminal pastes the path); a System drags as a capsule `.md` (text plus file promise), so dropping onto an agent chat hands over the context package; a finding drags as a Markdown snippet with evidence links (for issues or PR comments). | `Transferable` with file URL, plain text and Markdown representations |
| **Handoff** | Reading a doc, System, Decision or the Quality Report advertises an activity, so the iPad or iPhone companion offers "Continue reading" at the same paragraph. Works in reverse for objects the companion has. | `NSUserActivity` with a stable object id plus a scroll anchor. Theo owns companion semantics. |
| **Open in Editor** | ⌘E opens the doc or code at file and line in the preferred editor. VS Code: `vscode://file/{abs}:{line}:{col}` (documented). Cursor: same form with the `cursor://` scheme (verify). Zed: the `zed` CLI supports `path:line:col`, but a URL form with line is unconfirmed (verify; fallback opens the file without a line). Xcode: open the file via `NSWorkspace` with Xcode as the app; line positioning via `xed --line` is unlikely to be reachable from a sandboxed app (verify). Fallback for everything: the default app. | Priya decides the sandbox approach. The UX promise: the file always opens, at the line when the editor supports it. |
| **Share** | The Quality Report, a Briefing export and a Semantic Change Report can be shared as PDF or Markdown via the share sheet | Standard `ShareLink` |
| **URL scheme** | `plumb://repo/{id}/doc/{path}#{anchor}`, `plumb://repo/{id}/system/{slug}`, `plumb://…@{commit}` | Used for copy-link, the API, widgets and agent messages ("see plumb://…") |

### 9.1 Menu bar extra and the daily summary

**Glyph:** a monochrome template plumb bob.

- **Calm:** the bob hangs straight.
- **Needs attention:** the bob is tilted about 12° with a small count dot.
- **Drifting:** a source of truth is broken; the bob is tilted with a filled dot.
- **Scanning:** the bob gently sways (static under Reduce Motion).

The glyph stays monochrome (a template image) to respect menu bar conventions, so the meaning comes from shape.

```
┌───────────────────────────────────────────────┐
│  Plumb                         ⚙   ⏸ Watching │
├───────────────────────────────────────────────┤
│  TODAY · 9:00 summary                          │
│  Across 3 repos: 3 need you · 9 resolved      │
├───────────────────────────────────────────────┤
│  ◉ Telltale          In plumb       74 ▲3     │
│    3 need you · Claude Code live ●            │
│    ● ENGINE_ARCH refs deleted code     ›      │
│  ◉ helm-ui           Drifting       58 ▼6     │
│    2 sources of truth broken                  │
│  ◉ telemetry         All quiet      88        │
├───────────────────────────────────────────────┤
│  148 docs · 4 awaiting review · 0 broken refs │
│  · 7 potentially stale          (Telltale)    │
├───────────────────────────────────────────────┤
│  [Open Inbox]  [Search…  ⌘K]  [Open Plumb]    │
└───────────────────────────────────────────────┘
```

- The score sits beside each repo but is **secondary**; the state word leads. Clicking the score opens the Quality Report.
- ⏸ pauses watching (per repo or all), for battery or a big git operation.
- The popover is Liquid Glass, keyboard navigable, and closes on Esc.

---

## 10. Ten small delight details

1. **The plumb bob lives.** The menu bar bob tilts when the repo drifts out of true and settles with a tiny damped swing when you clear the Inbox. Under Reduce Motion it simply changes pose.
2. **Superseded docs look superseded.** In cards and lists the title is finely struck through at 60% opacity, with a glass pill "Current → ENGINE_ARCHITECTURE.md". ⌘↓ jumps there from the Reader.
3. **Code peeks that know about verification.** Hover a code reference in a doc to see the live lines. If they changed since you verified, the changed lines carry a soft highlight and "since 2 Nov".
4. **The Verify seal.** Verifying stamps a small embossed seal with the short commit hash, accompanied by a gentle haptic on Force Touch trackpads (`NSHapticFeedbackManager`).
5. **Agents have faces.** Claude Code, Codex, Cursor and other agents each get a distinct monochrome glyph in the Timeline and Agents screen (generic shapes, *not* their logos, to avoid trademark issues), so a burst of agent activity is recognisable at a glance.
6. **Type a date, travel in time.** `@feb 14` or a commit hash in the palette drops you into the Time Machine at that moment.
7. **"Since you were away."** After more than 3 days the Overview leads with a one-paragraph catch-up: what changed in knowledge, which agents ran and what resolved itself.
8. **Drag a System into your agent.** Dragging the Engine Trim header out produces `engine-trim.capsule.md`. Drop it onto a terminal or agent chat and the agent gets the compact context. The drag preview shows the token count.
9. **Worktree tint.** When the Lens is on a non-main worktree, the sidebar header gets a subtle tint plus the worktree name. You always know which reality you're reading. A shape cue accompanies the colour.
10. **Reading time that's honest.** "12 min · you've read 40%". The Reader remembers your position per doc, and the companion continues from it via Handoff.
11. *(bonus)* **Empty states that teach.** Each empty state explains in one sentence what Plumb looks for and where, so empty reads as "checked and clean" and never "broken".
12. *(bonus)* **The first aha is about *your* repo,** never a generic tooltip: "4 documents claim to describe your architecture."

---

## 11. What to deliberately CUT from v1

| Cut | Why | When |
|---|---|---|
| **Built-in Markdown editor** | The target user edits in Cursor, VS Code or Claude Code. Our editor would be worse, and it would compromise the promise "Plumb never modifies your files." Plumb wins on reading and judgment, and ⌘E is the bridge. | Maybe never. Revisit a frontmatter-only quick edit in v2. |
| **Any writes to tracked repo files** | Trust. Proposals from agents are shown with [Copy patch] [Open in editor]. The only repo-folder writes are opt-in and explicit: git hooks and annotation export. | v1.1 could add "Apply proposal to working tree" (explicit, undoable via git) |
| **Concepts as a top-level section** | Too fine-grained and AI-dependent | v2 |
| **Whole-repo force-directed graph** | A hairball has no information value and is a performance sink. The focused Map covers the real needs. | Never as a default |
| **Repo-wide automatic claim extraction** | Cost, noise, false positives. v1 has anchored statements (◐) plus on-demand per-document extraction. | v1.1 |
| **Knowledge decay *prediction*** | Needs a learning model and history to be credible. v1 shows the honest precursor: "co-change sensitivity" (◐: this doc changed after N% of changes to its system). | v1.1 |
| **Full documentation simulations** | v1 ships Map › Impact for remove and rename of a file, symbol or system. Multi-step "what-ifs" come later. | v1.1 |
| **Knowledge handover generation** | The capsule plus the Briefing export cover 80% of it | v1.1 |
| **Graphical decision trees** (multi-level) | v1 shows question → options → chosen per decision | v1.1 |
| **Project archaeology** (abandoned feature trajectories) | Needs mature temporal analysis | v2 |
| **CI checks** (headless) | Needs a CLI or headless binary and a separate distribution story. v1 ships local git hooks (warn-only) and the HTTP API. | v1.1 |
| **Team sync, shared cloud annotations, accounts** | Out of scope. Annotation export to the repo is the sharing mechanism. | Not planned |
| **Cross-repository search and knowledge** | v1 windows are per-repo. The menu bar and widgets are cross-repo for *status* only. | v1.1 |
| **Non-Markdown adapters beyond the essentials** | v1 indexes Markdown, agent instruction files (AGENTS.md, CLAUDE.md, `.cursor/rules`), ADRs, commit messages, and code *references and symbols* for linking. OpenAPI, test reports and config contradiction checks come later. (`package.json` engines is read as evidence only for setup conflicts.) | v1.1 |
| **Quick Look thumbnails, Focus filters, Touch Bar** | Low value | Later or never |
| **AsciiDoc and reStructuredText rendering** | Focus | v2 |

---

## 12. Cross-team requirements raised by this design

These are for the synthesis; each is owned elsewhere but drives the experience.

| To | Requirement |
|---|---|
| **Kenji (visual)** | The evidence grade grammar (● ◐ ○ ✓) must work in monochrome, on glass and at 11 pt, with shape-first meaning. Six authority labels and their styles. Time Machine tint plus a non-colour cue. Strata first-scan motion. Plumb bob icon and menu bar template glyph. A struck-title style for superseded docs. |
| **Priya (Mac architecture)** | The first deterministic aha card within about 30 s on a 500-doc repo. Exact search under 50 ms. Reader opens instantly from disk (index answers async). Historical "as-of" reconstruction of deterministic facts. Evidence fingerprints on findings. A local-annotation store, separate from the derived index (the index is rebuildable; judgments are not derived and must survive a rebuild). Security-scoped bookmarks. Editor-launch strategy under the sandbox. A Quick Look extension with a shared container. Map at 60 fps for 300 nodes. |
| **Theo (companion)** | The companion reads: Overview headline, Inbox, Findings, Systems, Decisions, Ideas, Reader, Timeline, Quality Report. Suggested lightweight actions: **(1) triage a finding (C/V/H/E/X → local annotation, synced back)**, justified because Morning Review on the iPad over coffee is the natural moment; **(2) "Flag for Mac"** (bookmark an object to deal with at the desk). **Verify should stay Mac-only**: it needs code inspection and records a lockfile. Handoff anchors at paragraph level. |
| **Ava (AI, MCP and agents)** | Every ○ output must carry model id, prompt version, content hash and evidence links for the "Why" popover. Déjà vu matching for rejected or deferred options with returned reasoning. A `get_capsule(system)` payload identical to "Copy agent capsule". Agent receipts with "said vs git" reconciliation. Never block the UI on a model; stream everything. |
| **Jordan (target dev)** | Please pressure-test: is ⌘E plus the capsule drag the right bridge into your agent workflow? Are 6 authority labels too many? Would you turn on the daily summary? |

---

## 13. Rejected alternatives (one line each)

- **Rejected: a dashboard-first home with tiles of charts**, because it creates score anxiety and buries the three items that need you. The Briefing leads with a sentence and a judgment queue.
- **Rejected: a single health number as the hero**, because it's unexplainable at a glance and invites gaming. The state word leads, and scores are secondary and always derivable.
- **Rejected: modal triage dialogs**, because judgment must be one keystroke.
- **Rejected: AI chat as the primary interface**, because it puts AI in the critical path and produces uncited prose. Ask is a mode of Search, and answers are fully footnoted.
- **Rejected: requiring frontmatter or tags**, because it violates "no manual upkeep". Frontmatter is honoured when present and never required.
- **Rejected: auto-archiving or auto-moving docs**, because the repo is the source of truth and the app never deletes or moves docs.
- **Rejected: a separate Time Machine window**, because the power is seeing *this* page as it was. A mode keeps the context.
- **Rejected: the global index across all repos as the default window**, because scope confusion is a real danger (main vs worktree vs other repo). One window per repo, with an always-visible Lens.
