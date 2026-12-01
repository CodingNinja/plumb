# ui-02: the "What the marks mean" key

## Context
The PO asked for an icon legend on screen during the first hours of using Plumb ("green half circle: foo, red half
circle: bar", using the real icons). A person meeting Plumb cold cannot ask what a seal, a half circle or a dashed
badge means (CLAUDE.md, "The person using Plumb can't ask us anything").

## Decision
- **One line in the page header**, in the unused space between the large title and the filter / "more" buttons
  (`ListHeader`: Documents, Systems, Decisions, Ideas, Findings, Agents; `TodayHeader`; beside the counts on the
  folder page; a quiet row above the Timeline list). Plain text and glyphs, no background, no banner, no animation.
- **Only the marks the page uses.** `MarkKeyPage.marks(for:)` lists them per page, most important first. The file page
  has none of its own, so it shows no key. When a page starts drawing a new mark, add it there.
- **One registry** (`PlumbMark`): glyph, short meaning, tooltip sentence. The glyph is drawn by the same view or
  symbol and colour the page uses (`ValidityMark`, `SeverityGlyph`, `DSBasisMark`, `FreshnessDot`, `HealthPhrase`
  symbols, the Timeline and Folder symbols). The words come from the existing sources: `HealthPhrase` /
  `DSHealthPhrase`, `DSValidity`, `DSSeverity`, `DSBasis` and `DSAuthority` (PlumbDesign, via `MarkKeyWords.swift`),
  `TimelineLineRow`, `FolderFileKind`, `ShellTooltip`. New sentences (authority meanings, timeline changes, file kinds,
  agent marks) are in `Resources/MarkKey.xcstrings`; no second vocabulary.
- **Narrow windows:** every mark that fits, else the first six, three or one and "N more", else
  "What the marks mean". "N more" opens a popover with every mark, its words and its tooltip sentence.
- **VoiceOver** reads the line as "Mark key: Needs a look, May be out of date, ..." (all of the page's marks, even when
  the line is truncated), with an action that opens the full list. Hide is a separate button. Increase Contrast
  darkens the words. Nothing animates, so Reduce Motion needs no case.

## When it shows (change these here)
| What | Value | Where |
| --- | --- | --- |
| X, the first hours | **10 hours** of Plumb open in front (active use, not wall clock) | `MarkKeyPreferences.firstHours` |
| Clock | adds 30 s every 30 s while Plumb is the active app, across all windows; stops at X | `MarkKeyUsage` |
| Stored in | `UserDefaults.standard`: `markKey.activeSeconds` (Double), `markKey.choice` ("", "shown", "hidden") | `MarkKeyPreferences` |
| After X | hides by itself | `MarkKeyPreferences.isShown` |
| Always reachable | View > Show Mark Key (**⌥⌘K**, a toggle), Help > Show Mark Key (no shortcut, so the two items do not clash), and a **Hide** button on the key | `MarkKeyMenuItems`, `MarkKeyBar` |
| A choice wins over the clock | Hide (or turning it off in the menu) keeps it hidden; turning it on keeps it shown, also after X | |

To reset for testing: `defaults delete <bundle id> markKey.activeSeconds; defaults delete <bundle id> markKey.choice`.

## Why
- 10 hours of active use is about a week of normal use for someone who opens Plumb a little each day: enough to learn
  the marks, short enough that the line stops using space once they know them.
- Active time, not wall clock, so a person who installed Plumb and came back a month later still gets the key.
- ⌥⌘K: no registry chord uses it, and it follows the View menu's other ⌥⌘ toggles. The shortcut lives in the menu item
  itself rather than `ShellCommandRegistry` (see handoff: the Keyboard Shortcuts window does not list it yet).
- Help menu entry: Plumb has a Help menu (`help.keyboardShortcuts`), so the item is there too (Mac apps put "what is
  this screen" help there).

## Revisit if
- The PO wants a different X, or "first launches" rather than hours.
- Pages gain marks: extend `MarkKeyPage`.
- A mark's tooltip changes: the key follows by itself where the words come from the shared sources; the
  `MarkKey.xcstrings` sentences need editing by hand.
