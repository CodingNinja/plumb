# m6b-01: one String Catalog per area

**Context.** APP_DESIGN §8.10 says one catalog per target, but M6b's parallel tasks would all edit the same `Localizable.xcstrings`, a JSON file that merges badly.

**Decision.** Each area owns `Sources/<Target>/Resources/<Area>.xcstrings` (PlumbRender Core: `RenderCore.xcstrings`) and reads it with `String(localized: "<key>", table: "<Area>", bundle: .module)` or `LocalizedStringResource(..., table: "<Area>", bundle: ...)`. Keys are dotted (`overlay.kind.claim`), English values live in the catalog (no inline `defaultValue`, so a missing table shows the key in tests instead of silently passing), and every entry carries a comment. Mac app reader strings go to `clients/apple/mac/Resources/Reader.xcstrings` (m6b-27). `scripts/check-catalogs.py` (in lint-apple) checks every catalog.

**Why.** Parallel tasks never share a file, and the table name says which area a string belongs to. A test (`overlayKindsAreLocalisedFromTheRenderCoreCatalog`) proves an area catalog compiles and resolves under PlumbKit's `swift test` (which needs Swift Build, decisions/m6b-01-swiftbuild.md).

**Revisit if** Xcode's String Catalog tooling starts extracting into one table per target automatically and fights the per-area tables.
