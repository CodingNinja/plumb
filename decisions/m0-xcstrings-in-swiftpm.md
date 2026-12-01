### m0-xcstrings-in-swiftpm · 2026-11-13 · M0 · String Catalog plurals are verified in the app's xcodebuild tests
Context: §8.10 wants a catalog per target with typed plural arguments.
Decision: PlumbCore carries Localizable.xcstrings. `swift build` copies .xcstrings uncompiled, so `swift test` can only check the catalog structure; rendered plurals are asserted in Apps/Mac/Tests and Apps/iOS/Tests (xcodebuild compiles the catalog).
Why: Evidence: a PlumbText.documentCount test returned the raw key under `swift test` and passes under xcodebuild.
Revisit if: SwiftPM compiles String Catalogs.
