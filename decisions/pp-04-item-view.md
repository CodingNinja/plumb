# pp-04: one item view for Today and Findings

Status: built (compiles; not tested, not rendered: token limit mode). Source: design/product-pages.md section 3 ("One item
view, one set of choices", "One agent action") and the "Changes to approved concepts" line on Today.

## What changed
- `Components/ItemView.swift` + `ItemViewData.swift`: Today's focused view of one item (b2-47), lifted out unchanged in
  look: "What Plumb noticed" on the left, "What it rests on" on the right, the three choices below ("Update the doc",
  "This is still true", "Not important"). It holds no state and has no keys of its own beyond the choices' shortcuts.
  The host owns ↩, J/K, Esc (Today's `BriefingFocusView` keeps its bar and key handling and now wraps `ItemView`).
- `ItemChoice` (was `BriefingDecision`, now a typealias) holds the three choices and which action each one carries out
  (first available of `preferred`). `ItemChoice.decisions(available:)` builds the buttons, so both pages pick the same
  action from the same list.
- `Findings/FindingItemView.swift`: the Findings detail pane draws `ItemView` from a finding. Its old FindingCard,
  evidence block, action buttons and "Why?" block are gone from the pane; the same facts are fields of `ItemViewData`.
  Many-selected still shows `FindingActionButtons` (bulk answers keep the six state verbs: they are a bulk tool).

## Choices I made
1. **Same choices, same mapping.** On Findings a finding that is Possible gets "Update the doc" = confirm; a finding that
   is already Confirmed gets "Update the doc" = copy the fix (confirm is not offered for a state it is already in). That
   is exactly what Today does with the same function.
2. **The six state verbs go under "More"** (Mark intentional, Back to possible, Mark document as history, and any
   verb that is not one of the three). Nothing is lost; the Judge menu and context menu are unchanged.
3. **Health words.** The item view shows the shared phrase (HealthLabel) for an open finding ("Needs a look") and for one
   marked right or resolved ("Up to date"); other states (dismissed, history, intentional exception, hidden) keep their
   state word, because they are not health claims. Today's items show no phrase yet (no change to Today; severity
   word stays).
4. **No ⌘1 to ⌘3 on Findings.** Those keys are Go > sidebar rows 1 to 3; a button shortcut would steal them while a
   finding is open. Today keeps them (as before). On Findings the choices have Tab/Space, VoiceOver, the Judge menu
   and the triage letter keys. `ItemView(showsShortcuts:)` carries the difference.
5. **One failure path.** "Couldn't save your answer. The item is back where it was." with Try Again is now on
   Findings too: `FindingsNotice.couldNotSave` uses Today's words (`screen.judgment.could_not_save`) and the same
   `TodayNoticeLine`. It stays until answered (Today's too). A conflict (evidence changed) keeps its own notice.
6. **One agent action, "Copy for an AI Agent".** Renamed in `triage.action.fix_prompt`, `findings.action.copyFix`
   (also the list's context menu and Safe to archive), and the P hint on Today's card. The item view carries it as a
   button on both pages. Today now shows it in the focused view when the item can be copied (it was P-only before,
   except when no choice existed). Behaviour of the choices is unchanged.
7. **Narrow width.** Side by side at 640 pt and above; below that the claim and evidence stack in one scroll (the
   Findings pane is 320 to 480 wide).
8. **Strings.** The new shared strings (`item.*`) live in TodayBriefing.xcstrings, the catalog of the view they came from.

## Not changed / needs the lead
- Edit menu item "Copy Fix for an AI Agent" (Commands.xcstrings `cmd.edit.copyFixPrompt`) and the menu bar's
  agent strings are outside this scope: rename to exactly "Copy for an AI Agent" (⇧⌘C is the spec's key; the registry
  has P).
- Evidence chips that opened a document by click are gone (the item view shows evidence as sentences). "Show in
  document" opens the finding's document at its line.
- The "developer line" (kind and state) is not shown on Findings (the pane has no profile at hand).
- Orphaned strings: `findings.detail.evidence/suggestion/text/actions`, `findings.why`, `.help`, `.expanded`,
  `.collapsed` (now `item.*`).

## How the reader (pp-10) adopts it
`ReaderStatementsContext` / `ReaderStatementRow` already carry a statement and its evidence. To adopt: build an
`ItemViewData` per statement (title = the statement, severity nil, `evidence` from the statement's lines, `place` = the
document, `decisions` from `ItemChoice.decisions(available:)` with the actions the statement allows), and draw
`ItemView(data:actions:showsShortcuts:false)` in the inspector or a sheet. The host maps `decide(choice)` to its own
judgment call with `choice.action(in:)`. No reader file needs the Findings or Today models.
