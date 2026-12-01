# lead-71: opening a finding highlights its evidence span

PO request (2026-11-26): clicking a finding (Today, a findings list, the reader inspector's Findings tab) opens its
document and visually marks only the part that caused the finding, not the whole section. Mac conventions followed:
Xcode's jump-to-line, and the Find indicator of Mail and Safari.

## What the protocol gives (no protocol change)

- `EvidenceRef.line_start` / `line_end` (1-based, inclusive lines of the file), with `path` or `doc_uid` naming the document.
- `FindingRow.line`: the line in the subject.
- No column, no byte range. So the span is **whole source lines**, trimmed of leading and trailing blanks and of blank
  lines at either end. That is small (a line or a few), never the section. A finer span needs a protocol addition
  (`EvidenceRef.col_start/col_end` or a byte range); not requested, listed as a v2 idea.

## Choices

1. **`EvidenceTarget`** (PlumbRender, `Reader/Evidence/EvidenceTarget.swift`): `findingID?`, `lineStart`, `lineEnd`.
   Built from the first evidence chip (strongest line first) that points at lines of the subject document (matching
   `doc_uid` or `path`), else from `FindingRow.line`. Nil when the protocol names no line in the subject: the document
   then opens as before.
2. **Route and opener carry it**: `DocumentOpening.Request.evidence` and `DocumentRoute.evidence`, both optional,
   Codable; routes saved before decode (synthesized `decodeIfPresent`). `DocumentRoute`'s `==` and `hash` ignore it:
   a second finding of an already open document focuses that window and the window marks the new span
   (`ReaderWindowRegistry`), as Xcode reuses the editor, instead of opening a window per finding. (An anchor still
   makes a different route, as before.)
3. **Where it is passed**: Today (`TriageController.openRequest`: only for `.open`, only for items that have a
   `findingID`; Verify and non-finding items open the document alone), the reader's Findings tab (`openFinding`: the
   card's Open button, and choosing a card). There is no other findings list that opens a document yet (Documents and
   Timeline rows carry no finding); they use the same `DocumentOpening.Request` and need only pass `evidence:` when they
   get one. Today previously opened only on Return; double-click now does the same (Mail: Return and double-click open
   a message).
4. **Source lines to bytes**: `documents.source` (the session's `panels.source` loader) is read until the target's last
   line is in; bytes = first non-blank line start (+ indent) ..< last non-blank line end (- trailing blanks).
   A line the file does not have (or only blank lines) means the text changed.
5. **Bytes to installed text**: the document's `SourceMap` (AM1 7: every run carries its source range), so inline
   formatting (`**`, links, entities) falls outside the span and non-ASCII text keeps its offsets. A code block is one
   run for the SourceMap, so `EvidenceSpan` maps it line by line, validating each rendered line against the source
   line (fenced or indented block); if they differ it falls back to the whole block, never to a wrong line. Mermaid,
   math and raw HTML blocks are one run each: the span is that block. The same function serves Rendered and Source
   mode (Source's lines are verbatim, one block per line).
6. **The mark** (`ReaderTextView+Evidence`): scroll so the span is centred (a span taller than the window starts under
   a top margin), `NSTextView.showFindIndicator(for:)` on exactly that range, and a soft accent tint (18%) kept as a
   rendering attribute on the layout manager, not a content change. The tint goes when the user selects or clicks
   (selection change notification) or scrolls the span out of view (checked at scroll stop), and is redrawn by
   overlay refreshes in between. Reduce Motion: tint only, no indicator.
7. **State** lives in `ReaderSession.evidenceFocus` (`pending` -> `show` or `changed`), not in a view: the session
   decides once the document holds the span (pages arrive one by one) or is complete without it. Views mark each
   request once. A live content update that replaces the document drops a shown mark.
8. **Fallback** (`changed`): the reading position goes to the nearest heading at or before the finding's line (the
   route's own anchor wins when it has one), and one line under the toolbar says "The text this finding points to has
   changed." (`evidence.changed` in `Reader.xcstrings`). No sheet, no error. A failed read of the source says nothing
   about the text, so it marks nothing and shows nothing.
9. Not done here: the too-large (source-only) state shows its own list view, with no text view to mark. The Changes
   mode does not mark (it shows section diffs, not the file's lines).

## PO approved 2026-11-27 (APP_DESIGN 4.5.3 and 4.5.9 updated in lead-75)

APP_DESIGN gains this behaviour once the PO approves: today the spec covers only scrolling to a heading anchor for
Open on Mac. Proposed text for the Reader chapter (4.5.9) and the Today chapter (4.5.3): "Opening a finding opens its
document at the lines that caused it: the span is centred, shown with the system find indicator and kept under a soft
tint until the next click, selection or scroll away (tint only with Reduce Motion). If those lines no longer exist, the
document opens at the nearest heading with the line 'The text this finding points to has changed.'" Also: double-click
on a Today card opens it (like Return). Not edited here (APP_DESIGN is the PO's).
