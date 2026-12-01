# qa-05: text styles, label styles, contrast (DS-04, DS-06, DS-13, X-04)

## Type tokens follow the text size (DS-06)
`Font.ds.*` tokens whose size matches a macOS text style are built from it (same size at the default text
size, so layouts don't move): title2/cardTitleSerif = title3 (15), title3 = headline semibold (13), body/bodyEmph
= body (13), callout/codeUI = callout (12), caption/captionMono/sectionLabel = subheadline (11), metric = title
(22). They now grow with `dynamicTypeSize` (the app's text size setting).
- `badge` goes from 10 to 11 pt (11 pt floor, audit DS-06): spec delta from §5.3.1 (badge 10/12) to 11/14.
- `title1` (20), `headline` (20 serif) and `pageTitle` (28 serif) have no macOS text style of that size, so
  they stay fixed. Moving them to title (22) / largeTitle (26) would shift every page title by 2 pt; left for
  the PO/perf-and-polish pass. Large titles are the least affected by a text-size need.
- `DSPill` height scales with `@ScaledMetric` (18/16 pt at default).

## Secondary text on selected rows (DS-04)
New `ShapeStyle`s `.dsSecondary`, `.dsTertiary`, `.dsQuaternary`: the DS grey normally, the system hierarchical
style when `backgroundProminence == .increased` (List's selected rows), exactly like Apple's `.secondary`.
`Color.ds.label*` stay as they were (source compatibility; they are `Color`). PlumbDesign's own components use the
new styles; other packages sweep their call sites in their own tasks (`.foregroundStyle(Color.ds.labelSecondary)`
-> `.foregroundStyle(.dsSecondary)`).

## Contrast (DS-13)
- label.tertiary light 6E6E76 -> 62626A (5.9:1 on content), HC light 55555C -> 4D4D54.
- signal.act light C8461A -> B83D12 (passes 4.5:1 on bg.sunken), HC light -> A8380E.
- New Increase Contrast values: label.quaternary 7C7C83 / 7E7E85, hypothesis 5F33B5 / CDB8FF.
Spec delta from §5.4; the table in scripts/gen-ds-colors.py is the source.

## Missing colour (DS-08)
A colour missing from the compiled catalog falls back to the §5.4 table value for the appearance and is logged
(subsystem app.plumb.design), instead of `preconditionFailure`.
