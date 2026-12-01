# Verify mode and Quick verify (design, b2-21)

Status: design for PO review. Nothing here is built. Mockups: `Tests/PlumbRenderTests/VerifyModeMock*.swift` (static
SwiftUI with fixture data, test target only), rendered light and dark to `design/Renders/verify-mode/` (local, git-ignored).

> PO, 2026-11-27: "We need to rethink the verify UI. Remember, this is to verify that a document is correct. [...] It
> should be an interactive verify mode that walks through the document's claims and provides tooling to help the user
> confirm. Have a 'quick' mode that uses the current version, but it's no good as is for very complex verifications."

## 1. What is wrong today

The Verify sheet (APP_DESIGN 4.5.9, `VerifySheetContent.swift`) asks the user to tick a list of file hashes, symbols and
literals. That list answers "what will Plumb lock?", which is Plumb's problem, not the user's. The user's question is
"is what this document says true?", and the sheet gives no help with it: no claims, no evidence, no "what changed since
I last looked". For a 3-paragraph README that is fine (you read it, it's right, press Verify). For a 150-claim
architecture spec it is a rubber stamp: the seal says "verified" while nobody checked anything.

Two jobs, two tools:

| | Quick verify | Verify mode |
|---|---|---|
| The job | "I've read it, it's right." | "Walk me through what this document claims and help me check each one." |
| Shape | One sheet, one screen, one button. | A focused review session in the reader window, one claim at a time. |
| Records | A whole-document verification at HEAD (today's lockfile). | Per-claim verifications for what was checked, refutations, exclusions, and an honest partial seal. |
| Like | Finder's "Get Info" + OK. | Mail triage, Photos/Lightroom culling, Xcode's issue navigator. |
| Time | Seconds. | Minutes to an hour; can pause and resume. |

## 2. Principles

1. **The document is the subject.** The document stays visible the whole time; the claim being checked is highlighted
   in place, with its paragraph around it. Evidence comes to the claim, not the other way round.
2. **One decision at a time, keyboard first.** A single key decides and moves on, like Mail (Delete moves to the next
   message) and Lightroom (P, X, U then the next photo). The mouse works for everything too.
3. **Risk first.** What most likely went wrong comes first: claims whose code changed, claims stated more firmly than
   their source, numbers and names. Claims that were verified before and whose evidence has not moved come last and
   can be accepted in bulk after a review list.
4. **Honest records.** Plumb records only what a person checked. "Verified 120 of 151 claims" is the seal, not
   "Verified". Skipped and Unsure claims keep their state. Bulk acceptance is recorded as such.
5. **Nothing is written until Finish.** Decisions live in a paused-or-running review session; Finish shows exactly what
   will be recorded, writes it in one step, and one ⌘Z undoes it. (Quick verify keeps today's one-step write.)
6. **No AI needed.** Every tool in this design is deterministic (index, git, the ledger). A "suggested verdict" slot is
   designed as a seam (section 11) and stays absent until M9 ships it.

## 3. Entry points

| Where | What it does |
|---|---|
| Toolbar **Verify** (the reader's one prominent action) | Pull-down button with a primary action (macOS toolbar `Menu(primaryAction:)`, like Mail's Reply/Reply All). Click: **Quick Verify…**. The arrow: **Quick Verify…** ⇧⌘V, **Verify Claim by Claim** ⌃⌘V, and **Resume Verifying (38 of 151)** when a session is paused (then the primary click resumes instead, and the button reads "Resume"). |
| Menu bar › Document | Quick Verify… ⇧⌘V · Verify Claim by Claim ⌃⌘V · Resume Verifying / Discard Paused Review… |
| ⇧⌘V | Quick verify sheet. The sheet itself offers **Verify Claim by Claim…** when claims need a look (section 9), so ⇧⌘V is never a dead end for a complex document. |
| V in Today triage (doc-level item, no finding) | As today it opens the reader's Verify; with this design it opens the **Quick verify** sheet, which shows the risky-claim count and the step-by-step button. |
| Findings on a stale document ("Its code changed since it was verified", drifted validity) | Primary button **Check What Changed…** opens Verify mode filtered to the claims behind the finding ("Changed since last verified" group first, the rest after). |
| Today items | "Resume verifying TRIM_CONTROL.md · 38 of 151 checked" (a paused session older than a day) and "3 claims in TRIM_CONTROL.md need an edit" (from Outdated verdicts, optional, section 6.6). |
| Claim popover / evidence card | Unchanged one-claim answers (V Still true etc.), plus a "Verify the Rest Claim by Claim" link when the document has unchecked claims. |
| Sidebar badge (b2-17) | A paused session shows a small "paused" glyph on the document row; its context menu has Resume Verifying. |

`⌃⌘V` is free in the menu bar (⌥⇧⌘V is Paste and Match Style system-wide and is avoided).

## 4. Verify mode: the screen

Verify mode is a **mode of the reader window**, not a new window or a sheet. Entering it rearranges the existing
split view, like Xcode switching its navigator to the Issue navigator, and leaving it restores the reader exactly.

```
┌ ● ● ●  ◧   Trim Control                       38 of 151 checked  ▬▬▬▬▭▭▭▭▭▭        [Pause]  [Finish…] ┐
│          Verifying · main @ a83f21d                                                                         │
├──────────────────────────┬──────────────────────────────────────────────┬──────────────────────────────────┤
│ [To Check | Checked | All]│  3.2 Position broadcast                      │ CLAIM 39 OF 151   ◐ Code changed │
│                           │                                              │ “The engine broadcasts trim      │
│ CHANGED SINCE VERIFIED  3 │ ✓  Each frame carries a 16-bit position and  │  position at 10 Hz using CAN     │
│ ▶◐ The engine broadcasts… │    a status byte, sent little-endian.        │  identifier 0x1F201.”            │
│   3.2 · line 42           │                                              │ ⚠ The code it cites changed      │
│  ○ Limits are read from…  │ ▶  ┃The engine broadcasts trim position at   │   yesterday, after you verified  │
│ FIRMER THAN ITS SOURCE  1 │    ┃10 Hz using CAN identifier 0x1F201.┃     │   on 2 Nov.                      │
│  ↑ Calibration values…    │    The controller lives in                   │ EVIDENCE                          │
│ NUMBERS, NAMES, PATHS  41 │    `trim_controller.cpp`.                    │ ▾ trim_broadcast.cpp:42   ● chg. │
│  ? TrimController::tick…  │                                              │   40  // Broadcast rate           │
│  ● Each frame carries…  ✓ │ ?  TrimController::tick() runs every 5 ms    │   41 − kBroadcastHz = 10;         │
│ …                         │    and clamps the target to the limits.      │   41 + kBroadcastHz = cfg.trimHz; │
│ UNCHANGED SINCE VERIFIED  │                                              │   9f0e2b1 · Sam Lee · yesterday   │
│  64          [Accept All…]│                                              │ ▸ "0x1F201" trim_broadcast.cpp:17│
│                           │                                              │ OTHER DOCUMENTS                   │
│                           │                                              │ ✕ CAN_PROTOCOL.md:88 says 20 Hz  │
│                           │                                              │ ✓ README.md:14 says 10 Hz        │
│                           │                                              │ [🔍 Search the repository      ] │
│ ✓31 ✕2 ⟳3 ⊘2  ?1  ⇥ 112  │                                              │ [✓ Correct V][✕ Wrong X][⟳ Out O]│
│                           │                                              │ [Not a Claim N] [Skip S] [Unsure U]│
└───────────────────────────┴──────────────────────────────────────────────┴──────────────────────────────────┘
```

### 4.1 Toolbar

- Title "Trim Control", subtitle "Verifying · main @ a83f21d" (the commit the session checks against).
- Centre: "38 of 151 checked" and a small linear `ProgressView` (determinate). The count is `.contentTransition(.numericText())`.
- Trailing: **Pause** (saves and leaves the mode; Esc does the same) and **Finish…** (⌘↩). Finish becomes the prominent
  (accent) button once every claim has a verdict; before that it is bordered, because finishing early is allowed
  but should not look like the expected next step.
- The mode picker and Show implementation stay available in the overflow; Open in editor (⌘E) stays.

### 4.2 The claim list (sidebar, 240-280 pt)

- A segmented control: **To Check** (default) · **Checked** · **All**.
- Groups, in this order (deterministic; section 5): **Changed since last verified** · **Stated more firmly than its
  source** · **Disagrees with another document** · **Numbers, names and paths** · **Everything else** · **Verified
  before, unchanged** (with **Accept All…**). Empty groups are not shown. Each group header shows its count.
- View › Sort by Document Order (⌥⌘O) switches to groups by section heading ("3.2 Position broadcast"), which is how
  some people prefer to read. The choice is remembered per user, not per document.
- Row (two lines, `rowRegular` 44 pt): claim marker, the claim's first words; second line section number and line in
  `caption`/`labelTertiary`. A decided row gets a trailing verdict glyph (section 6.1). The current row is the list
  selection (accent, as in a source list).
- Footer: verdict tallies with glyphs and words in the tooltip, and "112 to check".
- Clicking a row makes it the current claim. The list is a real `List` with selection; ↑/↓ move through it.

### 4.3 The document (centre)

- The normal reader view (TextKit 2, same typography and gutter), scrolled so the current claim sits in the upper
  third. The claim's sentence gets the system find-indicator bounce when it becomes current (off under Reduce
  Motion) and then keeps a soft accent tint with a 2 pt leading bar until it stops being current.
- The gutter shows ▶ at the current claim, and each decided claim's verdict glyph in place of its claim marker, so a
  glance down the margin shows progress through the text. Undecided claims keep their markers.
- Clicking another claim's pin or underline makes it current (it does not open the popover in Verify mode).
- Changes since verified: ⌥⌘3 still switches the centre to the section diff, with the current claim highlighted there.

### 4.4 The check panel (inspector, 360-420 pt)

Top to bottom:

1. **Header:** "CLAIM 39 OF 151" and the claim's state as a pill with its marker ("Code changed", "Not checked yet",
   "Stated more firmly than its source", "Supported", "Disagrees with CAN_PROTOCOL.md").
2. **The claim** in New York italic (as in the claim popover). Hedged claims show the hedge ("Hedged: 'probably'").
3. **Why it's here**, one line, the deterministic reason the claim ranks where it does: "The code it cites changed
   yesterday, after you verified it on 2 Nov." · "TRIM_CAL.md only says 'probably slot 3'." · "It names a number
   (5 ms) and a function." This line is the bridge between ordering and tools.
4. **Since you last verified** (only when the claim's own sentence changed since the last verification): a one-line
   word diff of the sentence, was/now.
5. **Evidence** (what Plumb found). One row per evidence item, disclosure to expand; the first changed item is
   expanded by default:
   - File or symbol: path:line, "Changed yesterday" or "Unchanged since 2 Nov" with the watch dot. Expanded: a code
     peek of the cited lines (±4 lines), with a blame column per line (short commit, author, age) and the lines changed
     since the last verification marked − / + (mini-diff colours as in the evidence card). The commit that last changed
     the range is a row under the peek: "9f0e2b1 Make trim broadcast rate configurable · Sam Lee · yesterday"; click
     opens it in History.
   - Literal: '"0x1F201" found in trim_broadcast.cpp:17' or 'not found anywhere in the code'.
   - Test: 'TrimBroadcastTests.testRate mentions kBroadcastHz'.
   - Space opens the focused evidence item large (Quick Look convention): a floating peek over the document with the
     whole function or ±30 lines, blame, the diff, and **Open in Editor** ⌥⌘E (at that line).
6. **Other documents:** documents that make the same claim (same claim key), split into "Says otherwise" (different
   value: "CAN_PROTOCOL.md:88 says 20 Hz") and "Agrees" (same value), plus refuted statements that match ("Recorded
   as wrong on 3 Oct: …"). Click opens the other document in a new tab at that line.
7. **Search the repository:** a search field prefilled with the claim's checkable tokens as tokens (`10 Hz`,
   `0x1F201`); results are `path:line` with the matching line, grouped by file, at most 50 in the panel (a full
   results window is not part of v1). ⇧⌘F focuses it (Xcode's Find in Project).
8. **Verdict bar** (pinned to the bottom of the panel, never scrolls away): two rows. Primary: **Correct** V ·
   **Wrong…** X · **Outdated** O. Secondary (smaller): **Not a Claim** N · **Skip** S · **Unsure…** U. Each button
   shows its key as a key-cap hint in the trailing edge (like menu shortcuts) and has a tooltip saying what it records.

The panel scrolls; the header and verdict bar do not.

## 5. Ordering (deterministic)

Each claim gets a group and a rank inside it. Inputs all exist in the index or ledger today except where marked.

| Group | Rule | Data |
|---|---|---|
| 1 Changed since last verified | claim state `drifted` or `contradicted` (evidence changed, a cited file or symbol is gone, a literal vanished) | `claim_states`, ClaimStatus `evidence_changed` / `contradicted` |
| 2 Stated more firmly than its source | a `provenance.certainty_escalation@1` or `provenance.refuted_restated@1` finding on the claim, or the claim matches a refutation | findings by claim, `claim_refutations` |
| 3 Disagrees with another document | a `consistency.claim_value_conflict@1` finding (same claim key, different value) | findings |
| 4 Numbers, names and paths | not verified before, and its checkable tokens include a number with a unit, a hex literal, a version, a code identifier, a path, a config key, a flag or a command | `claims.checkable_tokens` kinds (**missing on the wire**) |
| 5 Everything else | not verified before | |
| 6 Unchanged since verified | a claim-level or document-level verification exists and no evidence changed since | ledger verifications + `claim_states` |

Inside a group: never-verified before verified; then `unevidenced` before `supported` (a claim with no evidence needs
the human most); then document order. Skipped claims move to the end of the To Check list (Mail's "move to end"
pattern) and keep a skip glyph. Unsure claims stay in place with a "?" glyph.

## 6. Verdicts

### 6.1 The six answers

| Verdict | Key | Glyph | What it means | What Finish records |
|---|---|---|---|---|
| **Correct** | V | `checkmark.circle.fill` (signal.ok) | "I checked; it's true at this commit." | A claim-level verification (`verifications.claim_key`) locking that claim's direct evidence. |
| **Wrong…** | X | `xmark.circle.fill` (signal.act) | "This was never true / the inference is wrong." Opens the inline form (6.3). | A refutation (`refutations.record` shape) with the correct statement; agents are told not to repeat it. The claim is not verified. |
| **Outdated** | O | `clock.arrow.circlepath` (signal.watch) | "It was true; the code moved; the text needs an edit." Offers Open in Editor ⌘E at the line. | Nothing is verified for it. Optional "needs an edit" Today item (6.6). If the user edits the document during the session, the edited claim comes back as "Edited: check again". |
| **Not a Claim** | N | `minus.circle` (label.secondary) | "This sentence isn't a statement of fact (an example, a quote, a heading-like line)." | A claim exclusion: Plumb stops treating this sentence as a claim (new, 9.2). |
| **Skip** | S | `arrow.uturn.forward` (label.tertiary) | "Not now." Moves the claim to the end of the list. | Nothing. |
| **Unsure…** | U | `questionmark.circle` (label.secondary) | "I don't know." Opens a one-line note field ("Ask Sam about the default rate"). | Nothing verified; the note stays with the session and is shown on the claim's popover as "Your note". |

Moving without deciding: ↓ / J next, ↑ / K previous, ⌥↓ next undecided. A verdict moves to the next undecided claim
in list order after the glyph has shown for a beat (no delay under Reduce Motion; VoiceOver announces it, 10).

### 6.2 Undo

⌘Z undoes the last verdict (and moves back to that claim); ⇧⌘Z redoes. The session keeps the whole verdict history,
so undo works across pause and resume. Edit › Undo names it: "Undo Mark as Correct". After Finish, ⌘Z in the reader
undoes the whole Finish while `undo_until` holds (one judgment, `judgments.undo`), and the session reopens as it was.

### 6.3 Wrong: refute inline

Pressing X replaces the verdict bar with a form inside the panel (not a sheet: the evidence stays visible):

- "What's actually true?" (optional, one or two lines) prefilled with nothing; placeholder "e.g. The rate is set in
  engine_config.yaml (20 Hz by default)".
- "Why is it wrong?" (required, one line) placeholder "What you checked".
- A disclosure "Matches statements like this" showing the subject / predicate / object prefill from `claims.get`
  (`refutation_prefill`), editable, for people who care; collapsed by default.
- Copy under the form: "Plumb tells AI agents this is wrong, and flags documents that repeat it."
- Buttons: Cancel (Esc) · **Mark as Wrong** (↩, enabled when the reason is filled).

### 6.4 Bulk actions

- **Accept All…** on the "Unchanged since verified" group, and View › **Accept Exact Code Matches…**: claims whose
  every token resolved to a direct, unchanged symbol, path or literal match, with no finding and no other document
  disagreeing.
- Both open a sheet with a `Table`: checkbox, claim, section, evidence ("trim_controller.cpp exists"), all ticked.
  The user can untick rows or press Space on a row to look at it. Button: **Mark 64 as Correct**. Sheet copy: "Only
  accept these if you've read them. Plumb records that they were accepted in bulk."
- Bulk-accepted claims are recorded as Correct with `review = bulk` (spec delta 12.4) so later readers can tell a
  look from a check. In the list they show the Correct glyph with a small stack badge.

### 6.5 Pause, resume, leave

- Pause (toolbar, Esc, ⌘W on the window, quitting the app) saves the session at once; there is no "save?" prompt
  (decisions live in the session, nothing is lost). Leaving shows a one-line banner in the reader: "Verifying paused ·
  38 of 151 checked [Resume] [Discard…]".
- Resume returns to the claim you were on, same sort, same filter.
- A session is per document and per user, one at a time per document. Discard asks: "Discard your review of
  TRIM_CONTROL.md? Your 38 decisions will be lost. Nothing has been recorded yet." (destructive role).
- Sessions older than 14 days stay but get a Today nudge; they are never deleted silently.

### 6.6 Finish

Finish… (⌘↩) opens a sheet (summary mockup):

- Headline: "You checked 120 of 151 claims." (or "You checked every claim." when all are decided).
- One row per outcome with glyph, count and plain consequence:
  - Correct 104: "Verified at main @ 1c2d3e4. Plumb tells you if the code they rely on changes." (+ "12 accepted in bulk")
  - Wrong 3: "Recorded as wrong. AI agents are told not to repeat them."
  - Outdated 7: "Not verified. They need an edit." + toggle "Add a reminder to Today".
  - Not a claim 6: "Plumb won't treat these as claims again."
  - Unsure 4: "Left unchecked, with your notes."
  - Not checked 27: "Left as they are. You can check them later."
- "The document will show" with the seal preview: `✓ Verified 120 of 151 claims · 27 Nov · by you`.
- Optional note (as today).
- Warnings as today (uncommitted changes in cited files, not the default branch).
- Buttons: **Keep Checking** (Esc) · **Finish** (↩, prominent).
- After Finish: the sheet closes, the reader leaves Verify mode, the header seal animates (`.symbolEffect(.replace)`,
  alignment haptic, as today) and reads "Verified 120 of 151 claims". An "Undo Finish" item sits in Edit for the undo
  window.

Partial honesty rules:
- A document with every claim decided (Correct, Wrong, Outdated or Not a claim) and at least one Correct gets the
  full seal "Verified · 27 Nov"; anything less gets "Verified 120 of 151 claims".
- The document-level verification (freshness baseline) moves only when the session decided every claim; see open
  question 2.
- Wrong and Outdated claims never count towards "verified".

## 7. Quick verify (the sheet, rethought)

```
┌ Verify “Trim Control” ─────────────────────────────────────────────────────────────────┐
│ You're confirming this document is correct as of main @ a83f21d.                        │
│                                                                                         │
│ SINCE YOU LAST VERIFIED (2 NOV)                                                         │
│  ⟳ Section 3.2 Position broadcast changed (2 lines)                     Show Changes    │
│  ◐ trim_broadcast.cpp changed yesterday (9f0e2b1, Sam Lee)                              │
│  ↑ 1 claim is stated more firmly than its source                                        │
│                                                                                         │
│ ┌──────────────────────────────────────────────────────────────────────────────────┐   │
│ │ 3 claims need a closer look.          [Verify Claim by Claim…]                    │   │
│ └──────────────────────────────────────────────────────────────────────────────────┘   │
│                                                                                         │
│ ▸ Plumb will remember 12 files, 3 functions and 4 values this document relies on, so   │
│   it can tell you when they change.                                                     │
│ Note (optional) [_______________________________________________]                       │
│ ⚠ 2 cited files have uncommitted changes. Plumb verifies the committed version.        │
│                                                                    [Cancel]  [Verify ↩] │
└─────────────────────────────────────────────────────────────────────────────────────────┘
```

- **One screen, plain sentence first.** What you're confirming, as of which commit.
- **What changed since last time** (only when there was a last time): up to 3 deterministic lines from the section
  diff and the drifted lockfile entries, each with a "Show Changes" link (⌥⌘3 behind the sheet). Never verified:
  "Never verified before." and the document's claim count ("It makes 151 checkable claims.").
- **The nudge:** when any claim is in ordering groups 1-3, a callout with the count and **Verify Claim by Claim…**
  (switches to Verify mode with those claims first). No nudge when nothing is risky: Quick verify is the right tool.
- **What will be recorded**, collapsed into one sentence by default. The disclosure opens today's dependency list
  (checkboxes, kind, tier); hashes move to the row tooltip. Optional structural dependencies stay unticked.
- Note, warnings, Cancel / **Verify** (↩). The confirm button says "Verify", not "Verify against a83f21d": the commit
  is already in the first sentence.
- Records exactly what it records today (`documents.verify`, whole document). The seal reads "Verified · 27 Nov".

## 8. States

| State | Verify mode | Quick verify |
|---|---|---|
| Loading | The document shows at once; the list shows a small spinner row "Finding claims…"; the panel shows the first claim as soon as the list's first page arrives (< 150 ms target, not measured). | "Checking what changed…" line where the changes go; Verify enabled once the proposal loads. |
| Still indexing | Banner over the list: "Plumb is still reading this repository (412 of 2,300 files). More claims may appear." Checking works; Finish is disabled with the tooltip "Finish when Plumb has finished reading". New claims slot into their groups live. | "Plumb is still reading this repository. You can verify now; what changed may be incomplete." |
| No claims | Not entered: the menu item is disabled with the reason, and the Quick verify sheet says "This document doesn't state anything Plumb can check (files, names in the code, numbers). Verify it once you've read it." | Shows that line in place of the changes; Verify as normal. |
| All decided | The list's To Check filter shows a done state: `checkmark.seal` art, "Every claim is checked", **Finish…** prominent, ↩ finishes. | n/a |
| Document edited during the session | Banner: "TRIM_CONTROL.md changed. 2 claims you decided were edited; they're back in the list." Edited claims lose their verdict and show "Edited: check again". Unedited claims keep theirs (matched by claim key and ordinal). | The sheet reloads its proposal with the line "The document changed while this was open." |
| Repository moved on (new HEAD) | Banner: "The repository moved to 1c2d3e4. 3 claims you checked cite code that changed; they're back in the list." The session's commit moves to the new HEAD for everything whose evidence is unchanged. | Today's "the repository moved on: open the Verify sheet again" becomes an automatic reload with that line. |
| Conflict: another verification since the session started (another window, an import, an attested agent verification promoted meanwhile) | Finish shows an alert: "TRIM_CONTROL.md was verified in another window 5 minutes ago." Buttons: **Add My Decisions** (default: both kept; claims decided in both with different verdicts are listed in the summary for a choice) · **Review Differences…** · Cancel. | "This document was verified 5 minutes ago (in another window). Verify again?" |
| Agent says it's verified (attested) | The panel shows "An AI agent says this is verified (not checked by a person)" on the claims it covers; it never counts as Correct. | One line: "An AI agent says this is verified. Your verification replaces that." |
| Error loading claims | Panel: "Couldn't load the claims. [Try Again]" (and the reader stays usable). | As today: the error line with Try Again. |
| Plumb's service not running | Standard offline banner ("Plumb can't reach its background service. [Restart]"); decisions keep working (session is saved locally until it can be sent). | Verify disabled with the same line. |
| Past commit / archival view | Not available: "You're reading an older version. Open the current version to verify it." | Same. |
| Claim refuted earlier | Shown with ✕ and the earlier reason; verdicts still allowed (revoking is in Settings › Refutations). | n/a |

## 9. Data per step: what exists, what is missing

| Step | Needs | Exists | Missing |
|---|---|---|---|
| Enter, list claims | All claims of the document with id, key, ordinal, block, range, line, section, text, status, strength, token kinds, finding ids, last verified, refuted, excluded; paged | `documents.overlays` (pins with claim id, status, block, range); `claims.get` per claim | **`documents.claims`** (paged list of `ClaimSummary`, see 9.1). Overlays lack section, tokens, finding kind, verification and text. |
| Order | group inputs (section 5) | statuses, findings, refutations, verifications | token kinds on the wire; finding rule per claim (in `ClaimSummary`) |
| Current claim's evidence | chips, what changed, hunks, refutation prefill, last verified | `claims.get` (ClaimDetail) | nothing for v1 |
| Code peek with blame and age | lines, hunks since verified, per-line commit/author/date, last-changing commit for the range | `code.peek` (lines, hunks) | **`blame` on `code.peek`** (bounded `git blame -L` on one file range, cached by blob; streamed; never whole history; "Finding who changed these lines…" while it runs) |
| Sentence changed since last verified | the claim's text at the verified content | `documents.sectionDiff` (section level) | `was_text` on ClaimDetail (same claim key at the verified content oid) |
| Other documents | same claim key elsewhere, agree/disagree, matching refutations | the data (claims_value index, `claim_value_conflict`, `claim_refutations`) | **`claims.related`** (or a `related` field on ClaimDetail, max 20) |
| Search the repository | bounded literal search in the worktree | `knowledge.search` (documents only) | **`code.search`** (`git grep -F`, paged, cancellable, capped at 200 hits, worktree scope) |
| Open in editor | path + line | client (⌘E) | none |
| Session save / resume | draft verdicts, notes, refute drafts, current claim, sort, history for undo | none | **`reviews.get / reviews.save / reviews.discard`** (non-ledger store; 9.3) |
| Finish | one atomic write: claim verifications + lockfile per claim, refutations, exclusions, the partial document stamp, optional Today reminders; conflict check | `documents.verify` (whole doc), `refutations.record` (one), store `VerificationWrite.ClaimKey` (the ledger already supports claim-level rows), `judgments.undo` | **`documents.finishReview`** (9.2) |
| Not a claim | exclusion row + engines honour it | none | ledger `claim_exclusions` + L2 filter (9.2) |
| Partial seal | checked / total on the stamp | `VerificationStamp` | `claims_checked`, `claims_total`, `review` on `VerificationStamp`/`ValidityInfo` |
| Quick verify "what changed" | drifted entries, section diff summary, risky count | `documents.verification` (lockfile diverged entries, proposal), `documents.sectionDiff` | `risky_claims` count on `VerifyProposal` (or computed from `documents.claims`) |

### 9.1 `documents.claims` (new, read)

`{scope, doc_uid, cursor?, limit?}` → `{doc_uid, content_oid, claims: [ClaimSummary], next_cursor?, _meta}`;
`ClaimSummary = {claim_id, claim_key, ordinal, block_id, range, line, section_anchor, section_title, text, status,
strength, token_kinds[], findings: [{finding_id, rule_id}], last_verified?, verified_review?, refuted, excluded,
evidence: {direct_exact: bool, changed_since_verified: bool, count}}`. Max 2,000 per page (a document with more is
paged; the list streams). Group and rank are computed in the client from these fields so the rule stays visible in one
place (or in the daemon: either is fine; pick one in task VM-1).

### 9.2 `documents.finishReview` (new, write, x-human-only)

`{doc_uid, commit, base_verification_id?, verdicts: [{claim_id, verdict: correct|wrong|outdated|not_a_claim,
review: single|bulk, refutation?: {subject, predicate, object, reason, correct_statement?}}], reminders: bool, note?,
_meta (idempotency_key)}` → `JudgmentResult + {lockfile?, validity, checked, total, rechecks: [claim_id], conflict?}`.

- One ledger transaction, one judgment id (one undo). Writes a `verifications` row per Correct claim (`claim_key`
  set, lockfile = that claim's direct evidence), refutations (origin `claim`), `claim_exclusions` rows, and a
  document-level stamp row (`claim_key` NULL) carrying `claims_checked/claims_total` that becomes the document's
  verification only when every claim is decided (open question 2).
- Re-checks against HEAD: a Correct claim whose evidence differs between the session's commit and HEAD is not
  written and comes back in `rechecks`.
- `base_verification_id` mismatch → `PlumbCodeConflict` `error.review.verified_meanwhile` with the other stamp.
- `outdated`, `unsure`, `skip` write nothing except optional Today reminders for `outdated`.

### 9.3 `reviews.*` (new, draft state, not truth)

A review session is UI state, not a judgment, so it does not go in `ledger.sqlite` (judgments and receipts only).
Store it in the daemon's state database next to attention marks: `{review_id, repo_id, doc_uid, started_commit,
content_oid, base_verification_id, entries: [{claim_key, ordinal, verdict, note?, refutation_draft?, at}], history,
cursor_claim, sort, filter, updated_at}`. Daemon-side (not client-local) so Today, the sidebar badge, a second window
and crash recovery all see it, and so `finishReview` can validate the session it closes. Size: a few KB per session.

## 10. Accessibility and keyboard

### 10.1 Keyboard map (Verify mode)

| Key | Action | Menu |
|---|---|---|
| V | Correct | Verify › Mark as Correct |
| X | Wrong… (inline form) | Verify › Mark as Wrong… |
| O | Outdated | Verify › Mark as Outdated |
| N | Not a claim | Verify › Not a Claim |
| S | Skip (to the end) | Verify › Skip |
| U | Unsure… (note) | Verify › Unsure… |
| ↓ / J, ↑ / K | Next / previous claim | Verify › Next Claim, Previous Claim |
| ⌥↓ | Next undecided claim | Verify › Next Undecided |
| Space | Look at the focused evidence large (Quick Look peek); Space again closes | Verify › Look at Evidence |
| Tab / ⇧Tab | Move focus: list → document → evidence rows → search → verdict bar | |
| ⇧⌘F | Search the repository | Verify › Search the Repository |
| ⌘E | Open the document in the editor at the claim's line | Document › Open in Editor |
| ⌥⌘E | Open the focused evidence file at its line | Verify › Open Evidence in Editor |
| ⌥⌘3 | Changes since verified (centre) | View |
| ⌘Z / ⇧⌘Z | Undo / redo verdict | Edit |
| ⌘↩ | Finish… | Verify › Finish… |
| Esc | Cancel the open form; otherwise Pause and leave | Verify › Pause |
| ⌥⌘O | Sort by document order / by risk | View |

Single-letter keys work whenever focus is in Verify mode and not in a text field (search, note, refute form). A
temporary **Verify** menu appears in the menu bar while the mode is on (as Xcode shows Debug while debugging), so every
action and its key is discoverable. The evidence card's existing V / C / H stay as they are outside Verify mode; in
Verify mode C does nothing (see 12.6).

### 10.2 VoiceOver

- The list is a `List`; each row: label "Claim 39 of 151: The engine broadcasts trim position at 10 Hz using CAN
  identifier 0x1F201", value "Code changed since you verified. Not decided.", hint "Press V if it's correct, X if it's
  wrong."; decided rows' value says the verdict.
- After a verdict: an announcement (`AccessibilityNotification.Announcement`, priority high) "Marked correct. Claim 40
  of 151: …" and focus moves to the new current row, so a VoiceOver user can work only with V/X/O and the arrows.
- Custom rotors in the document: "Undecided claims", "Decided claims" (the existing "Claims" rotor stays).
- The panel is a group per section (Evidence, Other documents, Search) with headings (`.isHeader`) so VO+⌘H jumps.
- Code peeks are text with line numbers and "removed" / "added" spoken before diff lines; blame is the line's hint.
- The verdict bar buttons speak their full meaning ("Correct: records that this claim is true at commit a83f21d").

### 10.3 Other settings

- Reduce Motion: no find-indicator bounce, no auto-advance delay, cross-fade instead of slide between claims.
- Differentiate Without Colour: every verdict and state has a distinct glyph and a word (pills carry text).
- Increase Contrast: tints become 2 pt outlines; the current-claim tint gets a solid leading bar.
- Text size: the document follows the reader size (⌘+ / ⌘−); the panel follows the system size. Long claims wrap,
  never truncate, in the panel; the list truncates to two lines with the full text in the label.

## 11. AI seam (designed, not built)

- ClaimDetail already carries `ai_read` (a HypothesisLine). In the panel, a **Suggested verdict** row sits between
  "Why it's here" and Evidence: dashed iris container, sparkles, "Plumb's guess: Outdated. The rate became
  configurable in 9f0e2b1." with "Why?". It is shown only when the field is present; there is no placeholder and no
  disabled control today.
- Ordering may later add a group "Plumb's guess: likely wrong" between groups 3 and 4; the grouping code takes groups
  from a list so this is one entry.
- Never pre-selects a verdict, never auto-accepts, and bulk acceptance never uses AI signals (principle 4).

## 12. Spec deltas (for PO approval; APP_DESIGN is not edited here)

1. **4.5.9 Verify sheet** becomes **Quick verify** (section 7): sentence-first, "what changed since last time", a
   risky-claims nudge, the dependency list collapsed to one sentence, confirm button "Verify".
2. **4.5.9** gains **Verify mode** (sections 4-6, 8, 10) and its entry points (section 3): toolbar Verify becomes a
   pull-down with a primary action; new ⌃⌘V; a temporary Verify menu.
3. **5.4.5 Validity** gains a partial form of `verified_current`: "Verified 120 of 151 claims" (same glyph, the
   count in the label and VoiceOver value). `VerificationStamp` / `ValidityInfo` gain `claims_checked`,
   `claims_total`.
4. **Schema:** `verifications` gains `review TEXT CHECK (review IN ('single','bulk','document'))`; new
   `claim_exclusions(repo_id, doc_id, claim_key, ordinal, actor_kind CHECK = 'human', at, revoked_at)` honoured by
   claim extraction at L2 (excluded claims get no state, no pin, no findings; revocable in Settings › Annotations).
5. **Protocol:** new `documents.claims`, `documents.finishReview`, `code.search`, `reviews.get/save/discard`;
   `code.peek` gains `blame`; `ClaimDetail` gains `was_text` and `related`; `VerifyProposal` gains `risky_claims`.
6. **Keys:** in Verify mode, Wrong is X (Lightroom's reject), not C. Outside Verify mode the evidence card keeps
   V / C / H for now; aligning the card to V / X / O is recommended for a later sweep so one set of keys means the
   same thing everywhere (Today triage keeps C = Confirm the problem, which is a finding action, not a verdict).
7. **10.9 States:** a claim verified in a review (claim-level row) shows `verified`; a document-level verification no
   longer implies every claim is verified when the document's stamp is partial.

## 13. Build plan (after PO approval)

Four agent tasks; VM-1 and VM-2 can run in parallel, VM-3 needs both, VM-4 needs VM-3.

| Task | Scope | Size | Done when |
|---|---|---|---|
| **VM-1 backend reads** | `documents.claims` (paged ClaimSummary, token kinds, finding rule per claim), `code.peek` blame (bounded, cached by blob, cancellable), `claims.related`, `ClaimDetail.was_text`, `code.search` (git grep -F, capped), `VerifyProposal.risky_claims`. Catalogue + generated types + Go handlers + focused tests. | M-L (Sonnet; Opus if the blame cache needs design) | Ops answer on the fixture repo; a 10k-claim document pages; blame on a kernel-size repo is bounded (warns only). |
| **VM-2 backend writes** | ledger migration (`verifications.review`, `claim_exclusions`, stamp counts), `documents.finishReview` (one transaction, one judgment, undo, rechecks, conflict), `reviews.*` in the state DB, L2 honouring exclusions and claim-level verifications in `claim_states` and validity's partial form. | L (Opus: ledger migration + invariants) | Focused Go tests: finish writes exactly the verdicts; undo restores; conflict and recheck paths; companion/agent refused. |
| **VM-3 Verify mode UI** | Reader window mode (list, highlighted document, check panel, verdict bar, keys, Verify menu, undo, pause/resume, states of section 8, VoiceOver of section 10), fed by VM-1/VM-2 through ReaderBackend. Replaces the mockups' fixture types with real models; strings into `.xcstrings`. | L (Opus or Sonnet with the mockups as the spec; split list/panel if it passes 150 turns) | Renders light/dark under design/Renders/verify-mode/, keyboard-only walk of 20 claims, VO labels in code, quality bar section 8. |
| **VM-4 Quick verify + finish + bulk + entry points** | Quick verify sheet (section 7), the Finish summary sheet and conflict alert, bulk accept sheet, toolbar pull-down, ⌃⌘V, Today items (resume, reminders), Findings "Check What Changed…", sidebar paused badge. | M (Sonnet) | Every entry point opens the right mode; snapshots of every state cell. |

## 14. Mockups

Source (static, fixture data, test target only, not wired to anything):
`clients/apple/packages/PlumbKit/Tests/PlumbRenderTests/VerifyModeMock{Fixtures,Chrome,Screen,Panel,Sheets}.swift`. Rendered by
`Tests/PlumbRenderTests/VerifyModeRenderTests.swift` (writes PNGs only when `VERIFY_MODE_RENDER_DIR` is set; no
snapshot references are recorded).

| Render | Shows |
|---|---|
| `verify-mode-main.{light,dark}.png` | The main screen: list grouped by risk, document with the current claim highlighted, check panel with evidence, other documents, search and the verdict bar. |
| `verify-mode-evidence.{light,dark}.png` | Space on the code evidence: the large peek with blame, the change since last verified and Open in Editor. |
| `verify-mode-refute.{light,dark}.png` | X on a certainty-escalation claim: the inline "Mark as Wrong" form. |
| `verify-mode-finish.{light,dark}.png` | The Finish summary sheet with the partial seal preview. |
| `verify-quick.{light,dark}.png` | Quick verify sheet with what changed and the claim-by-claim nudge. |
| `verify-mode-states.{light,dark}.png` | Panel states: still indexing, no claims, every claim checked, conflict at Finish. |

## 15. Open product questions

1. **Toolbar Verify: Quick first or a chooser?** Recommendation: primary click = Quick verify, pull-down for Verify
   Claim by Claim, and Quick verify nudges to claim by claim when claims are risky. A chooser sheet adds a step for the
   common case; Mail's Reply/Reply All pattern keeps the frequent action one click.
2. **Does a partial review move the document's freshness baseline?** Recommendation: no. Only a review that decided
   every claim (or Quick verify) moves the document baseline; a partial review records claim-level verifications
   (their pins reset) and the "120 of 151" stamp, but the document's freshness keeps counting from the old baseline.
   Moving it would hide drift in the 31 unchecked claims.
3. **Where do review sessions live?** Recommendation: in the daemon's state DB (not the ledger, not the client), so
   Today, the sidebar and a second window see a paused review. Client-local would be less work (no `reviews.*` ops)
   but no Today item and no crash-proof resume across windows.
4. **Bulk accept: allowed at all, and for which claims?** Recommendation: allow it for "unchanged since verified" and
   "exact code matches" only, after a review list, recorded as `review = bulk` and counted in the seal ("12 accepted in
   bulk" in the Lock tab, not in the header). Without it, 150-claim documents will not get reviewed; hiding that it
   was bulk would make the seal dishonest.
5. **Outdated: just a verdict, or a Today reminder by default?** Recommendation: a toggle on the Finish sheet, on by
   default ("Add a reminder to Today: 7 claims need an edit"), one Today item per document, not per claim. The point
   of Outdated is that someone edits the text; a verdict with no follow-up is forgotten.
