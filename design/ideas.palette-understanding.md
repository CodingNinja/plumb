# Idea: a palette that understands (⌘K reads you back)

Status: idea, for the PO (2026-11-27). High-level; nothing here is built. Builds on decisions/b2-28-palette.md,
the fuzzy-search task, APP_DESIGN §4.5.18 (palette, Questions gallery) and §11.9 (Ask: operators compute).

> **PO 2026-11-27: accepted all five recommendations** (answer row on top when understood; preview on, ⌘Y full size;
> aliases per user first, opt-in shared file later; "why X" with no reason offers "Ask my agent to write the decision";
> MCP accepts plain questions and returns `understood` tokens). Build the first slice after the fuzzy search (b2-33) lands.

## 1. The core idea

You type the way you would ask a colleague ("helm ideas", "why sqlite", "stale in engine") and Plumb **reads it back
to you**: the words it recognised turn into soft tokens in the field, and one plain line under the field says what it
understood ("Ideas · in Helm · 3 open"). It understands because it knows this repository's own words: its system
names, folders, authors, branches, kinds and states, not a generic dictionary. The first row is then **the answer, not
a link**: the decision's one-line statement and its status, the rationale quote for "why", the count for "how many".
It needs no syntax, no AI and no network; every token can be removed or changed, so the user always sees and owns the
interpretation. The same understanding answers coding agents through MCP, so people and agents ask the repository the
same way. The line a jury would write: *"Plumb's palette shows you what it understood, and answers before you finish
typing."*

## 2. What people try to do with ⌘K in Plumb

1. Find ideas for a system: "helm ideas", "ideas about helm", "what ideas did we park for helm".
2. Recall a decision: "what did we decide about storage", "storage decision".
3. Learn the reason: "why sqlite", "why 10 hz".
4. Understand an area: "how does trim work" (the `explainArea` question).
5. See what is wrong somewhere: "stale docs in engine", "open findings helm", "contradictions about timeout".
6. Ask about history: "who changed trim last week", "what changed since monday", "docs changed on this branch".
7. Get agent rules: "agent rules for src/db", "what must agents never do in backend".
8. Jump to a document or section: "trim control §4", "CAN protocol framing".
9. Find the doc for some code: "TrimCal::store", "trim_gateway.cpp docs".
10. Act on the thing in front of them: "verify this", "mark this stale", "copy agent context for helm".
11. Open somewhere: "open helm in new window", "switch to the redesign worktree".
12. Run any command: "reindex", "show implementation".
13. Check what is authoritative: "source of truth for trim".
14. Look at a past state: "trim control at v1.2", "engine docs in march".

Most are a **kind** plus a **subject** plus sometimes a **state** or **time**. That is the grammar.

## 3. Directions

**A. More prefixes and slash commands** (`/ideas helm`, `!d storage`). Fast for experts, exact, cheap. But it is a
syntax to learn, it fails silently on "helm ideas", and nobody discovers it. Linear and Slack users tolerate it;
Mac users of Mail, Photos and Finder never see it. Keep the prefixes as accelerators only.

**B. Read-back tokens over the repo's vocabulary.** Words are matched against the repository's own names and a small
fixed grammar; matches become tokens (as Mail's "From: Anna", Photos' "Places: Paris", Finder's search tokens);
the leftover words stay text. Deterministic, instant, honest, works on day one. Limit: only what the vocabulary knows
("the boat thing" stays text until AI or an alias helps).

**C. Answer-first results.** The top row carries the answer itself (statement, status, rationale quote, count) and a
preview pane shows the item Spotlight-style, with actions on the keyboard. Big perceived intelligence for little
risk, because every answer is a field the index already holds. Limit: needs a clear idea of what the question is,
which B supplies.

**D. Conversational Ask first.** A free-form box, on-device model plans the query (`query.plan`). Feels magic when it
works, but it is M9 or later, slower than typing, can be wrong without showing why, and puts "AI" on the most-used
surface before it earns trust. Right as a later layer, wrong as the base.

## 4. Recommendation: B + C, with A folded in and D as a later layer

### 4.1 The interaction

Typing "helm ideas" (tokens form as each word completes; the line under the field reads back):

```
┌──────────────────────────────────────────────────────────────────────────┐
│ ⌕  [Ideas ×] [Helm ×] ▏                                 telltale · main │
│    Ideas in Helm · 3 open, 1 parked                                      │
├────────────────────────────────────┬─────────────────────────────────────┤
│ ANSWER  ◇ Tilt-aware helm damping  │ ◇ Tilt-aware helm damping   Open    │
│           Open · "revisit when IMU │ Helm · docs/helm/IDEAS.md §3        │
│           lands"                   │ "Damp the helm by tilt so…"         │
│ IDEAS   ◇ Helm presets       Open  │ Revisit when: the IMU driver lands  │
│         ◇ Haptic end-stops  Parked │ Related: ◆ Poll trim at 10 Hz       │
│ DOCS    HELM.md · Ideas            │                                     │
├────────────────────────────────────┴─────────────────────────────────────┤
│ ↩ open  → actions  ⌘Y preview  ⌫ remove token  ⇥ scope                   │
└──────────────────────────────────────────────────────────────────────────┘
```

Typing "why sqlite" (a "why" question on a subject finds the decision and quotes its rationale):

```
│ ⌕  [Why ×] sqlite▏                                                       │
│    The reason behind a decision about "sqlite"                           │
│ ANSWER  ◆ Use SQLite (WAL) for the index                    Accepted     │
│           "One file, no server, 4 readers + 1 writer in 5 ms"            │
│           decisions/m0-storage.md · 12 Nov · Persistence                 │
│ ALSO    ◇ Rejected: Postgres sidecar   "a server is too heavy for v1"    │
```

If no decision gives a reason, the answer says so plainly: "No recorded reason for choosing SQLite" plus the
documents that mention it. That counts as a real answer (§11.9).

Typing "stale in engine" (a state, then a system):

```
│ ⌕  [Stale ×] [Engine ×]▏                                                 │
│    Stale documents in Engine · 4 of 23                                   │
│ ANSWER  4 stale · 1 is a source of truth (TRIM_CONTROL.md)    [Open list]│
│ DOCS    TRIM_CONTROL.md  Source of truth · stale since 3 Nov  ▸ Verify   │
```

Typing "copy agent context for this" in a Helm window (a verb from the command registry, "this" = Helm):

```
│ ⌕  [Copy agent context ×] [This: Helm ×]▏                                │
│    Run: Copy agent context for Helm (≈ 1,800 tokens)                     │
│ ANSWER  > Copy agent context: Helm                         ↩    ⇧⌘C      │
```
After ↩ the panel closes and a small confirmation reads "Copied Helm context"; actions that change state
("mark stale") show "Marked stale · Undo" and ⌘Z undoes them, as every user change must (quality bar §2).

### 4.2 Understanding rules (deterministic, over the repo's own words)

- **Vocabulary, rebuilt after each index run:** kinds (idea, decision, finding, doc, section, rule, system, commit and
  their plurals and verbs: "decided", "rules"); states (open, parked, accepted, rejected, superseded, stale, contested,
  unverified, source of truth); system names, aliases and root folders; document titles; folder paths; authors from
  history; branches and worktrees; command titles (verbs); time phrases (today, yesterday, last week, since Monday,
  in March, at v1.2).
- **Question openers** map to one operator each: "why X" → decision about X with its rationale; "what did we decide
  about X" → decisions about X; "how does X work" → `explainArea`; "who changed X" → history of X with authors; "agent
  rules for X" → directives whose scope covers X; "how many…" → a count.
- **Order free:** "helm ideas", "ideas helm", "ideas about helm" give the same tokens. Filler words (about, for, in,
  the, our, we) are dropped only when they sit next to a recognised word.
- **Longest match wins** ("engine trim" is one system before "engine" + "trim"). Fuzzy matching (the running task)
  proposes "hlem" → Helm as a suggested token, never as a silent one.
- **Ambiguity is shown, not guessed:** if "helm" is both a system and a folder, the first token is the system (the
  richer object) and the read-back line offers "or the helm/ folder". Picks teach which one this user means.
- **Context words:** "this" and "here" mean the current document, system or selection; the reader's selection
  prefills the field as a selected token, so typing replaces it.
- **Leftovers stay text** and still search titles and document words, so understanding only ever adds.

### 4.3 Tokens

Native search tokens (SwiftUI `searchable(text:tokens:suggestedTokens:)`, as Mail and Finder): a capsule per
token with its kind ("System: Helm"); click opens a menu of alternatives (other system, folder, "use as text");
⌫ at a token removes it and leaves the word as text; prefixes still work and turn into the same tokens (`#helm` →
[System: Helm]), so experts lose nothing. VoiceOver reads "Search: Ideas, System Helm, 3 open ideas".

### 4.4 Inline answers and preview

The Answer row uses only stored fields: decision statement, status, rationale; idea status, why-not, revisit-when;
system freshness and open findings; counts. A preview pane on the right shows the selected row (Spotlight style),
⌘Y opens it full size (Quick Look's key; the spec's ␣ peek clashes with typing, a spec delta to note). Every answer
row says where it came from (path, date) and its basis (observed, inferred), and never shows "AI".

### 4.5 Actions

→ on a row opens its actions (Alfred's convention; Raycast uses ⌘K, which here opens the palette): Open in new tab,
New window, Copy link, Copy agent context, Verify, Mark stale, Reveal in Finder, Show implementation. Verbs can also
be typed first ("verify trim control"). Each shows its menu shortcut, so the palette teaches the menus.

### 4.6 Teach as you type, and learn

- The empty palette suggests real questions from this repository ("ideas for Helm", "why SQLite", "stale in Engine"),
  taken from the Questions gallery and filled with its own names. Recognised words tint before they become tokens.
- Picks are remembered per repository (Alfred-style): the row chosen for "hm" ranks first next time.
- Corrections become aliases: choose Helm for "boat" once and "boat" means Helm in this repository from then on
  (editable in Settings, never shared without the user).
- Quick keys, as Spotlight on macOS 26: a short abbreviation the user sets for a command ("ac" → Copy agent context).

### 4.7 What on-device AI adds later (M9 and after)

- Leftover text that the grammar cannot place goes to `query.plan` ("what did we give up on for steering" →
  [Rejected] [Helm]); the plan comes back **as the same tokens**, marked with a small sparkle the user can remove.
- Embeddings map synonyms to systems ("storage" → Persistence) as suggested tokens.
- A cited one-sentence answer under the Answer row for "how does X work" (`answer.cite`, uncited sentences dropped).
- None of it replaces a deterministic answer; with AI off the palette is unchanged.

## 5. How it fits what exists

- **Keeps b2-28:** fixed section order, two-step search, recents, footer scope, Return/⌘↩/⌥↩ rules. Adds one fixed
  Answer row on top (Spotlight's top hit) and the read-back line.
- **Fuzzy search** supplies the matcher for vocabulary words and the pick learning; understanding sits in front of it
  and narrows what it searches.
- **One parser, in Go:** a `knowledge.understand(query, context)` call returns tokens, alternatives, operator and
  leftover text. The palette calls it per keystroke (local socket, cheap) and still shows title matches instantly; the
  MCP `search` tool takes the same plain query and returns `understood` with its rows, so an agent asking "agent rules
  for src/db" gets the directives and sees how it was read. A seam: the grammar is data (vocabulary + rules), and the
  AI planner is one more source of tokens behind the same call.

**First slice (v1, no AI):** kind + system + state tokens from lists that already exist (ideas, decisions, systems,
findings), the read-back line, the Answer row for decisions and ideas, and "why X". Then: "this" and selection
context, → actions with undo, time phrases and authors, directives by path, MCP `understood`, aliases and quick keys.
AI layer in M9.

## 6. Open questions for the PO

1. **Where the Answer row sits.** Recommend always on top when the query was understood, absent otherwise, so the
   fixed sections below never move. Users love the first row being the thing they asked for.
2. **Preview pane by default?** Recommend on, at a wider panel (≈ 820 wide) only while a row has something to show;
   ⌘Y for full size. Spotlight and Raycast users expect it; ␣ peek moves to ⌘Y (spec delta).
3. **Learned aliases: per user or shared with the repo?** Recommend per user on this Mac in v1; later an opt-in
   `.plumb/aliases` file so a team shares its words (and agents gain them too).
4. **Should "why X" with no recorded reason offer an action?** Recommend yes: "No recorded reason" plus [Ask my agent
   to write the decision], which copies a prompt. It turns a gap into a fix, which is Plumb's whole point.
5. **Does the MCP tool accept plain questions or only structured filters?** Recommend both: plain text in, the
   `understood` tokens and rows out, so agents and people share one language.

## 7. What it might take

**Exists:** systems (title, root paths, freshness, open findings), decisions (status, statement, rationale,
subsystem, superseded by), ideas (status, why not, revisit when, subsystem), findings (state, severity), directives
(scope glob, modality), documents (paths, titles, freshness), timeline (commits with authors), scopes, the command
registry, the operator table (§11.9), fuzzy matching and pick learning (in progress).

**Missing:** the `knowledge.understand` grammar and vocabulary snapshot; system aliases; author name normalisation
(emails to people); a time-phrase parser; counts per operator in one call; native tokens in the glass panel; the
Answer row and preview views; → actions with undo for state changes; alias and quick-key storage; the `understood`
field on MCP search; eval fixtures of 50 or so real queries with their expected tokens (the gate for every change).
