# m7a-01: One String Catalog per area, compiled for swift test

**Context.** APP_DESIGN §8.10 wants every user-facing string in a catalog with typed arguments. M7a tasks run in parallel, so a single catalog would be a merge hotspot. SwiftPM 6.3 (`swift build`) copies `.xcstrings` into the resource bundle **without compiling them**, so `String(localized:)` returns the key under `swift test`; Xcode does compile them (checked: `Plumb.app/.../PlumbShell_PlumbShell.bundle/Contents/Resources/en.lproj/ShellCore.strings`).

**Decision.**
- Each area owns `Sources/PlumbShell/Resources/<Area>.xcstrings` and reads it with `ShellText.resource(key, table: "<Area>")` (bundle `.atURL(Bundle.module.bundleURL)`, as PlumbCore does). Core's own copy (sidebar titles, sections, saved-filter titles, ShellError sentences) is `ShellCore.xcstrings`.
- `make test-shell` (and the PlumbShell step of `test-apple-pkg`) builds with `swift build --build-tests -Xswiftc -warnings-as-errors`, compiles every `Resources/*.xcstrings` into the built `PlumbShell_PlumbShell.bundle` with `xcrun xcstringstool compile`, then runs `swift test --skip-build`. Tests that assert resolved copy first `#require(ShellText.isCompiled(table:))`, so a plain `swift test` fails with a message that says to use make, instead of comparing keys.
- A build-tool plugin was not used: it would be out of this task's scope, would need xcstringstool inside the plugin sandbox, and would double-produce the `.strings` that Xcode already builds for the app.

**Why.** Real lookups in tests catch missing keys and plural mistakes; the extra step reproduces exactly what Xcode does.

**Revisit if** SwiftPM starts compiling String Catalogs itself (then drop the xcstringstool step and the precondition).
