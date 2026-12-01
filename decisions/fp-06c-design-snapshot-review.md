# fp-06c: PlumbDesign snapshot review (2026-11-28)

Policy followed: decisions/m6b-01-snapshot-policy.md (delete the reference, record it with
SNAPSHOT_TESTING_RECORD=missing, list it here). Every mismatch was diffed pixel by pixel (size, changed pixels, max
channel delta, changed area) and the light pictures were looked at side by side, old against new, plus dark where
the dark diff differed from light. Nothing was re-recorded blind.

PlumbCoreTests, PlumbCompanionTests and PlumbIntelligenceTests already passed (no change). PlumbDesignTests had
82 snapshot mismatches in 20 tests and no other failures (the 3 known issues are qa-05's macOS text-size note).

## Causes (all intended, from landed and documented work)

| Cause | Where it shows |
|---|---|
| qa-05 DS-05: `Color.ds.accent` follows the system accent (decisions/qa-05-accent.md) | selected row, focus rings, link buttons, spacing bars and accent swatch: indigo -> system blue |
| qa-05 DS-06: badge text 10 -> 11 pt, pill height scales | DSPill, authority badges, "Checked"/"Possible" pills, row badges |
| qa-05 DS-13: `label.tertiary` 6E6E76 -> 62626A, `signal.act` C84A1F -> B83D12 (light) | intent labels (max delta 12), severity dots (16), swatch sheet (24); dark unchanged |
| qa-05 DS-07: EmptyState wraps ContentUnavailableView | empty states (system layout and title colour) |
| pp-15 words sweep: freshness ring holds no word (decisions/pp-15-words-states-sweep.md); "Never verified" -> "Not checked yet"; "Freshness" row -> "Health", "Why 57" -> "What changed", "Drifting (57)" -> "May be out of date (57)" | rings, validity marks, freshness popovers, knowledge cards |
| pp-18/pp-19 plain names: "Agent says" -> "AI assistant says", "Copy fix for an AI agent" -> "Copy for an AI assistant", "suspected findings" -> "suspected things to check" | basis marks, finding cards, AI-off empty state |
| b2-10: the unchecked AI claim marker is a neutral questionmark circle, not the AI sparkle | claim markers and stacks, TextKit images |
| Knowledge card shows its health line ("Up to date", "Needs a look") under the summary | knowledge cards, catalog |

## Test change

- `CardsTests.knowledgeCards`: the frame grew from 740x700 to 740x780. The cards gained the health line and the
  five-card board overflowed the old frame, which cut off the top edge and the focused card's ring. That was the
  test's frame, not the product.

## Re-recorded (82 references, every mode that failed)

DocumentRowTests everyStateAt44, compactAt28; BasisComponentTests pillVariants, basisMarks, intentLabels (light,
increaseContrast, reduceTransparency), authorityBadges; CardsTests findingCardsFull, findingCardsCollapsedAndDismissed,
knowledgeCards; PanelsTests emptyStates, inspectorSections, freshnessPopoverFreshAndUnknown, freshnessPopoverDrifting;
SignalAtomsTests severityAndFindingDots (light, increaseContrast, reduceTransparency), validityMarks,
claimMarkersAndStacks, textKitImagesMatchTheViews, freshnessDotsAndRings; CatalogTests catalogSmoke (light);
SwatchSheetTests swatchSheetInFourModes (light, increaseContrast, reduceTransparency); SnapshotSupportTests
swiftUIViewInFourModes, appKitViewInFourModes.

## Determinism caveat

References that show the accent were recorded with the macOS default accent (no `AppleAccentColor` set, so blue).
On a Mac set to another accent colour those references fail. Pinning the accent inside PlumbSnapshotSupport is
outside this ticket (Sources/PlumbSnapshotSupport): listed as a follow-up in handoffs/fp-06c.md.
