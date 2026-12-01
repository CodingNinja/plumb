# pp-15: words and states sweep (decision record)

Finishes what pp-01 (health words) and pp-02 (StateView) left out of scope.

## One source for the health words

`PlumbDesign` cannot import `PlumbShell`, so the words moved down: `DSHealthPhrase` (PlumbDesign, `Signals/HealthPhrases.swift`,
strings in `Signals.xcstrings` as `phrase.*`) holds the six titles and their help, and `DSHealthPhrase.combined(freshness:validity:)`
holds the "worsen by the seal" rule. `HealthPhrase` in PlumbShell keeps the symbol and colour and reads its title and help from
`DSHealthPhrase` (`HealthPhrase.words`, `HealthPhrase.init(_:)`); `HealthWords.phrase(freshness:)` and `(freshness:validity:)` delegate. The
twelve `health.up_to_date...kept_as_record` strings left `Health.xcstrings` (replaced by one pass-through `health.words %@`), so no
phrase is written twice.

## PlumbDesign words

- `DSFreshnessBand.word` is the phrase (Fresh to Up to date, Drifting to May be out of date, Stale to Needs a look, Unknown to Not checked
  yet, Exempt to Kept as a record); `.help` is the phrase's help, so FreshnessDot's tooltip reads "May be out of date. Some of what it is
  based on has changed since Plumb last checked. Open it to see what changed."
- `DSValidity.word` is the phrase too (verified: Up to date, changed since checked: May be out of date, evidence broken and suspected
  inaccurate: Needs a look, never verified: Not checked yet). The claim-level detail stays as a second line: `DSValidity.detail`
  ("Evidence broken", "May be wrong"), spoken after the phrase and kept in the tooltip. `shortWord` (Reader header) is still the detail
  wording, except "Never verified", which is now "Not checked yet".
- `KnowledgeCardModel.spokenLabel` says one health phrase (`healthPhrase`) plus the detail, instead of two overlapping words.
- The freshness ring no longer prints its band word inside the ring (the phrase does not fit at 28 or 56 pt and would shrink to
  unreadable); the phrase is in its tooltip and VoiceOver label and beside it in the popover.
- The popover and inspector heading "Freshness" is now "Health" (pp-01 renamed the column); the indicator hint reads "Shows why Plumb says this".

## Window, SystemCard, states

- `window.today.needs_you %lld` ("Needs you: %lld") was unused; deleted.
- SystemCard's health line: stale and drifting, fresh, unknown, exempt and unset use `HealthPhrase` drawn by `HealthLabel` (same words,
  symbol, tooltip and VoiceOver as every page). Open problems ("3 things need a look") and competing guides ("Needs a look · Several
  documents claim to be the main one") keep the count or kind after the phrase. Removed, planned, no documents and few documents are not
  health claims and keep their own words. Choice to approve: "Docs up to date" and "Can't tell if docs are up to date" are now "Up to date"
  and "Not checked yet" (the latter's tooltip says Plumb will check it; for a system whose documents name nothing checkable that is
  generic, not wrong).
- Documents: `LibraryLoadingView`, `LibraryFailureView`, `LibraryEmptyView`, `DocumentsIndexingView` are thin wrappers over `StateView`
  (loading, failure/offline by `plumbCode`, empty, still reading with progress). Knowledge still calls `LibraryEmptyView`, so the names stay.
  Empty "Needs a look" filter: "Nothing needs a look." only when Plumb is not reading; while it is, "Nothing needs a look so far. Plumb is
  still reading your files, so more may appear here." Both, and the empty category, gain a "Show All Documents" action.
- Today: new `TodayScreenStatus.offline`; with no rows yet, `TodayScreenData.pageState` draws `StateView` for loading, offline (Reconnect
  Now) and failed (Try Again), and drops the headline so no count sentence is claimed. With rows already loaded, the notice over them stays
  (its button reads Reconnect Now when offline). Today's own still-checking and briefing sentences are untouched.
