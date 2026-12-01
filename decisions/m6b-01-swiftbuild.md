# m6b-01: PlumbKit tests build with `--build-system swiftbuild`

**Context.** Under `swift build`/`swift test` with SwiftPM's native build system (Swift 6.3.3, Xcode 26.6), `.process("Resources")` copies `DS.xcassets` and `*.xcstrings` into the resource bundle uncompiled: no Assets.car, no `.strings`. Probed in this task: every `Color.ds.*` resolved to clear (0,0,0,0), every snapshot reference came out blank, and `String(localized:table:bundle:)` never found a table. Snapshot coverage in four modes is an M6b acceptance check, so that is not usable.

**Decision.** The Makefile runs PlumbKit's `swift test` with `KIT_BUILD := --build-system swiftbuild` (test-apple-pkg, test-reader-demo). Swift Build compiles the asset catalog (Assets.car) and the catalogs (`en.lproj/<Table>.strings`), so colours resolve per appearance and catalog lookups work. PlumbClient keeps the native build system (no resources). PlumbCoreTests' catalog test now checks the compiled plural at runtime ("1 document" / "2 documents"); before, it could only read the raw JSON (lead grant, 2026-11-24). M7a's PlumbShell uses the same flag.

**Why.** It is the only way to get real colours and strings under `swift test` without moving package tests into xcodebuild (which would serialise on the Xcode lock). Costs: a separate build directory (`.build/out`), a cold build of about 8 minutes under heavy load (load average ~300) and 12 s incremental; libtool prints third-party "has no symbols" warnings, which the Make filters hide and scripts/check-warnings.sh ignores (no path in our code).

**Revisit if** the native build system compiles resources, Swift Build leaves preview and becomes the default (drop the flag), or the cold build starts hitting the 15-minute `SWIFT_TEST_TIMEOUT`.
