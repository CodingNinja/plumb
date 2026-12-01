# nav-03: system icons, choices and spec deltas

Context: design/ideas.drill-in-navigation.md §7 (curated symbols, matcher, store, Change Icon…).

## Decisions
1. **No backend field.** Icons are stored client-side, as the spec says: `<data dir>/shell/system-icons.json`
   (`$PLUMB_DATA_DIR`, else `~/Library/Application Support/Plumb`), keyed `repos[repositoryID][systemKey]`, each
   `{symbol, origin: automatic|chosen}`. It sits behind `SystemIconPersisting`, so moving it to the daemon later
   (if icons must sync between Macs) changes one type. Writes are atomic and off the main thread.
2. **Origin is stored.** The spec stores "the pick"; we also store whether Plumb or the person picked it, so
   "Use Automatic Icon" can be disabled (with a tooltip saying why) when the icon is already automatic, instead of
   being a button that seems to do nothing.
3. **Systems nothing matches are not stored** (they show the generic symbol). Spec delta: §7 says the first pick is
   stored. A score-0 pick is no pick, and the first run often sees an empty summary (index not ready); storing the
   generic symbol would freeze it forever. They are re-matched on the next `assign`. The generic symbol may repeat
   (it means "no match"); every matched symbol is unique among the systems on screen.
4. **De-dup by strength.** `assign` lets the strongest matches choose first (ties by key), each choosing from the
   symbols not yet taken. Stored picks of systems on screen are taken first. Symbols of systems no longer present are
   free again.
5. **Seam shape.** `SystemIconPicking.pick(input, from:)` gets only the *available* symbols, so de-dup works for any
   picker (keyword or later a model) without the protocol knowing about siblings. A nil answer falls back to keywords.
6. **Own string table** `SystemIcons.xcstrings` (nav-01 owns `Navigation.xcstrings`). Each symbol's spoken name is
   `icons.name.<symbol>`; the Swift list carries the English name as the fallback when catalogs are not compiled.
   Keywords are English matching data, not shown text, so they are not in the catalog (revisit with localisation).
7. **Matching rules beyond the spec** (kept simple, all in `SymbolMatcher.swift`): words are lower-cased, split at
   punctuation, paths and camelCase, plurals folded; a word equal to a keyword scores 2, one sharing a 4+ letter
   prefix scores 1; the weights are the spec's 3/2/1 for name/folders/summary. The symbol's plain-name words count
   as keywords.

## Revisit if
- Icons must follow the person across Macs (move the file to the daemon, keep `SystemIconPersisting`).
- Real systems show poor picks: measure on a real repository's systems before tuning keywords (not measured yet).
