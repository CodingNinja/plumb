# lead-29: the PlumbRenderTests SIGSEGV is AppKit returning a nil font

## Context

PlumbRenderTests crashed the whole test process with SIGSEGV (signal 11) during parallel runs, three times on
2026-11-25 (`~/Library/Logs/DiagnosticReports/swiftpm-testing-helper-2026-11-25-{192703,193705,225334}.ips`). All
three fault in `swift_getObjectType` <- `tryCast` <- `swift_dynamicCast` <- `AttributeContainer.init(_:including:)` <-
`RenderStyleSheet.platformContainer` <- `typeAttributes(font:paragraph:)`, at address **0x0** (`far` = `x0` = 0).

## Cause (measured, not guessed)

The value being cast is a **nil `NSFont`**. `NSFont.systemFont(ofSize:weight:)` and `monospacedSystemFont(ofSize:weight:)`
are declared non-null, so Swift stores the nil unchecked; the first dynamic cast that reads it (AttributeContainer's) calls
`swift_getObjectType(NULL)`.

AppKit (UIFoundation) returns the nil when its typeface cache races: the last font of a typeface is released on one
thread (an autorelease-pool pop at the end of a Swift job runs `-[__NSFontTypefaceInfo dealloc]`, which takes the
cache lock) while another thread asks for a font of the same typeface (`+[__NSFontTypefaceInfo
typefaceInfoForPostscriptName:options:]`). The crash reports show exactly this: in 193705 thread 1 is in
`__NSFontTypefaceInfo dealloc` from `objc_autoreleasePoolPop`, threads 9 and 10 wait in `typefaceInfoForPostscriptName`
under `+[NSFont systemFontOfSize:weight:]` from `RenderStyleSheet.makeFont`, and thread 8 faults on the nil.

Before lead-29 every `RenderStyleSheet` made and owned its fonts, and a sheet lives for one block build
(CodeBlockExtension, TableExtension, Math, Mermaid, callouts... each make their own), so fonts were created and freed
constantly on the cooperative pool, in tests (parallel suites) and in the app (`RenderService` is an actor building off
the main actor while the main actor makes its own fonts).

Experiments (a standalone `swiftc -O` program, 64 threads x 4000 fonts, each in its own autorelease pool):

| setup | nil fonts |
| --- | --- |
| one thread | 0 |
| 64 threads, no lock | 3,300-5,600 per run |
| 64 threads, creation under one lock (fonts still freed) | ~230 per run |
| 64 threads, no lock, one font per weight and design kept alive | 0 |
| 64 threads, creation under one lock, every font kept | 0 |
| same, plus 32 threads freely making and freeing scaled/descriptor fonts | 0 on both paths |
| 64 threads, no lock, retry up to 8 times on nil | ~2,200 still nil |

So the trigger is the typeface dying, not concurrent creation alone; a lock alone does not fix it and retrying does not
either. Keeping the fonts alive does.

The suspects in the task card, checked:
- (a) a shared sheet with unsynchronised caches: **no**. Every `RenderStyleSheet(context:)` call site makes a local sheet
  for one build; there is no static or shared sheet. The per-sheet caches are only touched by the one build that owns it.
- (b) shared mutable paragraph styles: **no**. Paragraph styles are mutable copies made inside one sheet (or
  `CodeParagraphStyles`) and never mutated after they are cached.
- (c) `AttributeContainer(_:including:)` unsafe concurrently: **no**. It is only the first code that dereferences the nil.

## Decision

`RenderStyleSheet` now gets its fonts from `SharedFonts`, a private process-wide store: a `Mutex<[FontKey: Made]>`
where each font is made once, under the lock, and never released. Pinning the fonts pins their typefaces, so the
dealloc/lookup race cannot happen for any typeface the reader uses (including descriptor-derived fonts in
`ExtrasText.scaleFonts` and `TableCellText.tabular`, which share those typefaces). `Made` is a final class marked
`@unchecked Sendable` holding the font: platform fonts are immutable once made, and RenderDocument already carries
them across actors inside its Sendable attributed strings.

The store is bounded: base sizes step 13...21 in whole points (ReaderSession increments by 1, RenderContext clamps),
times the reader's elements, two designs per style, three weights and italic: a few hundred fonts at most.

No public API changed; rendered output is identical (the same factory makes the same fonts, only once); every
existing snapshot test passes untouched.

## Why not the alternatives

- Lock around creation only: measured, still ~230 nils per run.
- Retry on nil: measured, does not converge under churn.
- Building `[NSAttributedString.Key: Any]` instead of AttributeContainer: the nil would just crash later (or draw
  with no font); the conversion is not the bug.
- Making the sheet Sendable or main-actor confined: the sheet was never shared; confining builds to one actor would
  serialise rendering and still race with the main actor's own font churn.

## Regression tests

`Tests/PlumbRenderTests/Build/Core/RenderConcurrencyStressTests.swift`:
- `sheetFontsAreNeverNilWhileSheetsComeAndGoOnManyThreads`: 48 tasks x 400 short-lived sheets, one font each, checking
  the font's bits for nil (about 1.5 s). Before the fix: 178-638 nil fonts per run at this and larger sizes (and, with
  the font fed through `typeAttributes` as a run does, the process died with signal 11 on the reported stack). After:
  0, every run.
- `manyConcurrentBuildsOfCodeBlocksMatchASerialBuild`: concurrent `RenderService` builds of a page with a code block
  across every base size and style (16 tasks x 24 builds), each checked against a serial build and dropped
  (end-to-end guard; it did not reproduce the crash on its own, the sheet test does).

## Revisit if

- Base size stops being whole-point steps (pinch zoom, arbitrary sizes): bound the store, but never evict the last font
  of a typeface.
- Another module makes fonts off the main actor in a hot loop (PlumbDesign `DSPlatformFont.font` is only used on the
  main actor today): route it through the same kind of store.
- Apple fixes the UIFoundation race (re-run the experiment table above).
