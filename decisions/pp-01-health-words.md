# pp-01: one health vocabulary (decision record)

Source of truth for the words: design/product-pages.md section 3. Code: `PlumbShell/Components/HealthWords.swift`
(`HealthPhrase`, `HealthWords`, `HealthLabel`), strings in `Resources/Health.xcstrings`.

The five phrases: **Up to date** · **May be out of date** · **Needs a look** · **Not checked yet** · **Checking…**.
Each has a tooltip (the phrase, then what it means and what to do), a VoiceOver label in the same words (the explanation
is the hint), and its own SF Symbol shape plus a semantic colour (checkmark.circle green, half circle amber,
exclamationmark.circle orange, dashed circle grey, circular arrows grey). Counts: "3 need a look" (`HealthWords.count`).

## Mapping: old wording to new

| Where | Old | New | Why |
|---|---|---|---|
| Freshness band (Documents, Today systems) | Fresh | Up to date | same meaning |
| | Drifting | May be out of date | some of what it cites changed |
| | Stale / "Out of date" | Needs a look | much changed, so a person decides (Documents already counted stale under "needs attention") |
| | Unknown / unchecked | Not checked yet | never rounded up |
| | Exempt | Kept as a record | a sixth, non-health state (see below) |
| Document health line (cards, table) | freshness dot + word, plus validity word | one phrase: freshness, worsened to Needs a look by "evidence broken" or "suspected inaccurate", to May be out of date by "changed since checked" | one line, not two marks; a seal of "never verified" adds nothing |
| Repository state (sidebar, menu bar rows) | Needs you | Needs a look (row shows "3 need a look") | |
| | Drifting | May be out of date | |
| | All quiet | Up to date | |
| | Indexing | Checking… | |
| | Out of date (index behind) | May be out of date | |
| | Paused, Lost access, Folder missing, No documents yet | unchanged | not health claims |
| Today source of truth | In sync / Drifting / Not assessed | Up to date / May be out of date / Not checked yet | |
| | Competing guides, Conflict | Needs a look · Competing guides / Needs a look · Conflict | the kind follows the phrase |
| Counts | "n need attention" (Documents) | "n need a look" | |
| | "Needs attention" filter, "Nothing needs attention." | "Needs a look", "Nothing needs a look." | |
| | "n items need your judgment" (sidebar Today, receipt VoiceOver) | "n items need a look" | |
| | "n problems" (Agent Context VoiceOver) | "n need a look" | |
| | "n things need your judgment." (Today headline, menu bar) | "n things need a look." | |
| | "Nothing needs you today." / empty state | "Nothing needs a look today." | |
| | "n problems fixed themselves overnight" | "n things that needed a look fixed themselves overnight" | |
| | "n key documents mention code that was deleted." | "n key documents may be out of date: they mention code that was deleted." | |
| | "NEEDS YOU" section label | "NEEDS A LOOK" | |
| | "n awaiting review" (menu bar stats) | "n need a look" | |
| | "(n stale)" session receipt | "(n may be out of date)" | |
| | "The same claim is out of date in n documents" | "...may be out of date..." | |
| Menu bar glyph VoiceOver | "all quiet" / "drifting, n items need you" / "n items need you" | "up to date" / "may be out of date, n items need a look" / "n items need a look" | |
| Column, group and sort name | Freshness | Health | the cells now hold health phrases |

Kept on purpose: Today's opening sentence "One thing in X is worth your judgment today." (per the doc). Its
none-case ("Nothing needs your judgment right now") became "Nothing needs a look right now." because it has no
count to keep the phrase for and the old wording was the colliding "needs your judgment".

## Choices to approve (convention-led, overridable)

1. **A sixth state, "Kept as a record"**, for documents exempt from freshness (generated references, records of the
   past). They are not health claims, so none of the five fits; showing "Up to date" would overclaim and "Exempt" is
   jargon.
2. **Stale maps to Needs a look, not May be out of date**, so the Documents "need a look" filter, its count and the
   health line agree (the filter was already stale OR broken OR doubted evidence).
3. **The sidebar and menu bar repository dot now takes the phrase's symbol** (check, half circle, exclamation, dashed,
   arrows) so the state reads without colour; paused, lost access and unknown keep the plain dot.
4. **Repository "calm" becomes Up to date.** The repository summary does not say whether every document was checked;
   when index state says it is behind or running, the word is May be out of date or Checking….

## Not changed (outside pp-01's scope)

- PlumbDesign's own words (`FreshnessDot` tooltip "Drifting", `DSValidity` words "Verified", "Evidence broken",
  "May be wrong") still show on Reader, Findings and Knowledge pages: pp-10 and the other page tasks switch them.
- Window.xcstrings, Findings, Knowledge catalogs still hold "needs you" style wording; other agents own them.
- b2-52's SystemCard health line: swap its health function to `HealthWords.phrase(freshness:)` and `HealthLabel`.
