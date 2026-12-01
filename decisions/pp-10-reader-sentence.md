# pp-10: the reader's one sentence (decision record)

Source: design/product-pages.md section 4 ("The page that knows when it's wrong"). Code: `PlumbRender/Reader/Screen/`
`ReaderSentenceModel.swift` (words and rules), `ReaderSentenceView.swift` (the margin note), `ReaderStatementsView.swift`
(the list behind it), `ReaderSession+Statements.swift` (show in text, open request). Strings: `ReaderScreen.xcstrings`,
keys `reader.sentence.*` and `reader.statements.*`.

## What the person sees

One sentence under the title and meta line, in the shared health words, with a shape beside it (never colour alone):

| Situation | Sentence |
|---|---|
| statements whose evidence changed or is contradicted | "2 statements here may no longer be true" (opens the list) |
| nothing changed, statements known, no check running | "Up to date: checked 3 days ago" ("just now", "yesterday") |
| never compared | "Not checked yet" |
| a check is running, or the page's statements have not arrived | "Checking…" |
| the daemon says evidence is broken or doubted, or freshness is stale | "Needs a look: <reason>" (opens the findings) |
| drifted, drifting, or the code changed after the last check | "May be out of date: <reason>" (opens the findings) |
| exempt from freshness | "Kept as a record: Plumb doesn't check it for being out of date" |
| the page's statements could not be read | "Couldn't read this page's checks just now" (claims nothing either way) |

Never overclaims: "Up to date" needs the statements to have arrived (`ReaderSession.overlaysReady`, new), no check
running (`meta.indexing`), and nothing flagged. Before anything is known the header says "Checking…". At-risk statements
win over "Checking…" (a known risk is worth saying), and over everything except "Kept as a record".

"Checked" is the index time of the snapshot the page was read from (`meta.indexedAt`): when Plumb last compared it with
the code. The verification stamp ("Verified 13 Nov · a83f21d · by you", the old seal text) is not dropped: it joins the
tooltip.

## The list (click, or Shift-Command-J)

A popover under the sentence (Mail-style, closes with Escape). One row per at-risk statement, in reading order: the
statement quoted in New York italic with a rule in the margin; "Why it may be wrong" in a plain sentence (changed vs
contradicted); "It relies on" (the evidence chips, changed ones marked); "What changed" (the was/now mini-diff); buttons
**Show in Text**, **Open Finding**, **Copy for an AI Agent**, then "After you've looked" with the claim's own answers
(Still true, It's wrong now, ...) so the one plain choice from section 4 is there. It reads the session live: answering
a statement removes it, and the last one leaves "Nothing left to look at here."

Reused, not rebuilt: `EvidenceCardController` (claims.get, answers, fix prompt copy), `EvidenceChipsView`,
`EvidenceMiniDiff`, `EvidenceFlow`, and the evidence mark for Show in Text (`ReaderSession.focusEvidence`'s
`EvidenceFocus`, so the same scroll, tint and find indicator, which respects Reduce Motion). The claims lens
(Shift-Command-K) is the existing at-risk highlight for the whole page; this does not add a second one.

## Folded in

The seal glyph and its text are gone from the header status row. `ReaderHeaderModel.seal` stays as data (the tooltip uses
`seal.text`). VoiceOver: the sentence is one element with the sentence as its label, `help` (plus what a click opens) as
its hint, and `accessibilitySortPriority(10)` so it is read before the title.

## Choices to approve / spec deltas

1. **Words are duplicated, not imported.** `HealthPhrase` lives in PlumbShell, which depends on PlumbRender; the sentence
   needs the same words and symbols inside PlumbRender. The five phrases and their help texts are copied verbatim into
   `ReaderScreen.xcstrings`. Seam: when `HealthPhrase` moves to PlumbDesign, delete the copies and map `Kind` onto it.
2. **Shift-Command-J** is the shortcut (free in `CommandRegistry`; Control-Command-J is Show Implementation). It is bound
   on the sentence button itself, so it works while that page is in the window. The **menu item is not built** (see Needs):
   it needs a registry entry, `ReaderCommands`, `ReaderMenuCommands` and `ReaderContentView` (outside this task's scope).
   The seam is ready: `ReaderSession.requestStatements()` bumps `statementsRequest`, and the header opens its list.
3. **At risk = evidence changed or contradicted.** Refuted (already judged) and not-checked claims are not counted;
   hypotheses (AI) count only while AI is available.
4. **The statements list is built in the reader** (brief: do not import Today's focused item view). Seam for pp-04:
   `ReaderStatementsContext` and `ReaderStatementRow` are the only places to replace with the shared item view.
5. **Open Finding** uses `ReaderScreenActions.openFinding` (new); where the window does not pass it, it opens the
   Findings tab (`showFindings`). The Mac window passes only `showFindings` today, so it opens the tab, not the one finding.
6. **"Describes v1"** (the third answer, from the existing claim mapping) is shown as the card shows it; its wording is
   not mine to change here but it is jargon (a candidate for the copy pass).
