import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import Testing

/// Fails when an element of the reader has no committed reference in all four modes (APP_DESIGN §15.1, BUILD_PROMPT
/// M6 acceptance). The lists below are the elements; where the code can enumerate them (block kinds, claim states,
/// PlumbDesign's views), the test reads the enumeration, so a new case without a snapshot fails here instead of
/// slipping through.
@Suite("Reader snapshot coverage")
struct ReaderSnapshotCoverageTests {
    private static let root = SnapshotRoot.tests()

    private static func ref(_ id: String) -> SnapshotReference { SnapshotReference(id) }

    private static let screen = "PlumbRenderTests/Reader/Screen/ReaderScreenSnapshotTests/"
    private static let composed = "PlumbRenderTests/Composition/ComposedReaderSnapshotTests/"
    private static let extras = "PlumbRenderTests/Build/Extras/ExtrasSnapshotTests/extras.extras"
    private static let coreBlocks = "PlumbRenderTests/TextKit/ReaderSnapshotTests/coreBlocksInTheReader-_.core-blocks-"

    // MARK: Block kinds

    /// What shows each render-tree block kind: the composed reader page (all of them), and the kind's own picture.
    static let blockKindReferences: [RenderDocument.BlockKind: [SnapshotReference]] = {
        let page = [1440, 960].map { ref(composed + "everyBlockKindAndInlineStyle-_.elements-\($0)") }
        let core = [1440, 960].map { ref(coreBlocks + "\($0)") }
        var table: [RenderDocument.BlockKind: [SnapshotReference]] = [:]
        for kind: RenderDocument.BlockKind in [.heading, .paragraph, .blockquote, .list, .thematicBreak] {
            table[kind] = page + core
        }
        for kind: RenderDocument.BlockKind in [.callout, .details, .htmlRaw, .footnoteDefinition] {
            table[kind] = page + [ref(extras)]
        }
        table[.code] = page + ["swift", "go", "unknown", "long-wrapped", "long-nowrap"].map { ref("PlumbRenderTests/Code/CodeSnapshotTests/code.\($0)") }
        table[.mermaid] = page + [ref("PlumbRenderTests/Diagrams/MermaidAttachmentTests/renderedWellInFourModes.well-rendered"), ref("PlumbRenderTests/Diagrams/MermaidAttachmentTests/failedWellInFourModes.well-failed")]
        table[.math] = page + ["aBlockFormulaViewInFourModes.math-block", "anInlineFormulaViewInFourModes.math-inline", "aFailedBlockFormulaViewInFourModes.math-failed", "theReaderShowsInlineAndBlockMathInFourModes.math-reader"].map { ref("PlumbRenderTests/Math/MathTests/" + $0) }
        table[.table] = page + ["simpleTableInFourModes.table-simple", "numericColumnsInFourModes.table-numeric", "wideTableScrollsInFourModes.table-wide"].map { ref("PlumbRenderTests/Tables/TableSnapshotTests/" + $0) }
        return table
    }()

    @Test func everyRenderBlockKindHasPictures() {
        for kind in RenderDocument.BlockKind.known {
            #expect(Self.blockKindReferences[kind] != nil, "block kind \(kind) has no snapshot listed")
        }
        let pairs = Self.blockKindReferences.flatMap { kind, refs in refs.map { ("block kind \(kind)", $0) } }
        #expect(snapshotProblems(pairs, root: Self.root).isEmpty, "\(snapshotProblems(pairs, root: Self.root))")
    }

    // MARK: Markers

    @MainActor @Test func everyClaimMarkerStateIsInTheGutterPictures() async throws {
        let fixture = try await GutterFixture.make()
        let drawn = Set(fixture.everyMarker.compactMap { overlay -> DSClaimState? in
            if case let .claim(state) = overlay.state { state } else { nil }
        })
        #expect(drawn == Set(DSClaimState.allCases), "the gutter fixture misses a claim state")
        let findings = fixture.everyMarker.contains { if case .finding = $0.state { true } else { false } }
        #expect(findings, "the gutter fixture has no finding marker")
        let broken = fixture.everyMarker.contains { if case .reference(.broken) = $0.state { true } else { false } }
        #expect(broken, "the gutter fixture has no broken-reference marker")
        let pairs: [(String, SnapshotReference)] = ["gutter-lens-off", "gutter-lens-on"].map { ("gutter markers", Self.ref("PlumbRenderTests/Gutter/GutterSnapshotTests/everyMarkerState-_.\($0)")) }
            + [1440, 960].flatMap { width in
                ["off", "on"].map { ("composed markers", Self.ref(Self.composed + "everyMarkerState-_-lens.markers-lens-\($0)-\(width)")) }
            }
        let problems = snapshotProblems(pairs, root: Self.root)
        #expect(problems.isEmpty, "\(problems)")
    }

    @Test func everyClaimStatusHasACardAndAPopover() {
        var pairs: [(String, SnapshotReference)] = []
        for status in ClaimStatus.allKnown {
            let base = "PlumbRenderTests/Reader/Evidence/EvidenceCardSnapshotTests/"
            pairs.append(("card \(status.rawValue)", Self.ref(base + "theCardInEachState-status.card-\(status.rawValue)")))
            pairs.append(("popover \(status.rawValue)", Self.ref(base + "thePopoverInEachState-status.popover-\(status.rawValue)")))
        }
        pairs.append(("focused card", Self.ref("PlumbRenderTests/Reader/Evidence/EvidenceCardSnapshotTests/theFocusedCardDrawsTheRing.card-focused")))
        pairs += [1440, 960].map { ("unfolded card", Self.ref(Self.composed + "evidenceCardUnfolded-_.card-\($0)")) }
        let problems = snapshotProblems(pairs, root: Self.root)
        #expect(problems.isEmpty, "\(problems)")
    }

    // MARK: Reader panels

    /// Header, banners, the five inspector tabs (each in its loaded and its empty/loading/failed state), the sheets,
    /// the Thread, the hover peeks, the three modes and every screen state.
    static let panelReferences: [(String, SnapshotReference)] = {
        var list: [(String, SnapshotReference)] = []
        func add(_ subject: String, _ ids: [String]) { list += ids.map { (subject, ref($0)) } }
        add("header", [screen + "headerVariants.header-variants", screen + "theFrontmatterGridWhenOpen.frontmatter-grid"])
        add("banners", [screen + "everyBanner.banners", screen + "supersededWithItsActions.superseded"])
        let inspector = "PlumbRenderTests/Reader/Inspector/InspectorSnapshotTests/"
        add("inspector about", ["aboutOfABareDocument.about-bare", "aboutWithEverySection.about-full"].map { inspector + $0 })
        add("inspector findings", ["findingsEmptyAndLoading.findings-states", "findingsWithDismissedShown.findings-full"].map { inspector + $0 })
        add("inspector history", ["historyEmptyAndLoading.history-states", "historyList.history-full"].map { inspector + $0 })
        add("inspector links", ["linksEmptyLoadingAndFailed.links-states", "linksOutline.links-full"].map { inspector + $0 })
        add("inspector lock", ["lockEmptyAndLoading.lock-states", "lockWithADivergedEntry.lock-full"].map { inspector + $0 })
        let sheets = "PlumbRenderTests/Reader/Sheets/SheetsSnapshotTests/"
        add("verify sheet", ["verifyWithoutAWarning.verify-clean", "verifyWithTheWorkingTreeWarning.verify-warning", "verifyWithAnInlineError.verify-error"].map { sheets + $0 })
        add("refute sheet", ["refuteEmptyReason.refute-empty", "refuteFilledWithAnError.refute-error"].map { sheets + $0 })
        let thread = "PlumbRenderTests/Reader/Thread/ThreadSnapshotTests/"
        // b2-20 made the thread the whole document's (the reader's section highlighted, a "this section" filter) and
        // split the empty, indexing and failed states into their own tests.
        add("thread", [
            "threadOfTheWholeDocumentWithTheReadersSectionHighlighted.thread-full",
            "threadWithASelectedSymbolAndItsParagraphs.thread-selected", "threadFilteredToThisSection.thread-this-section",
            "threadOfASectionWithNoCode.thread-empty-section", "threadOfADocumentWithNoCode.thread-empty",
            "threadWhileIndexing.thread-indexing", "threadAfterAFailure.thread-failed",
        ].map { thread + $0 })
        add("peeks", [
            "codePeekWithAMiniDiff.peek-code-diff", "codePeekWithoutChanges.peek-code", "documentCardPeek.peek-doc",
            "footnotePeek.peek-footnote", "peekThatSaysTheTextIsNotThere.peek-notice",
        ].map { thread + $0 })
        let modes = "PlumbRenderTests/Reader/Modes/ReaderModesSnapshotTests/"
        add("modes", ["source-small", "source-large-first-chunk", "changes-verified", "changes-unverified", "changes-empty"].map { modes + "modes." + $0 })
        add("states", [
            "loadedWithFrontmatterAndGutter.loaded", "loadingIsAStaticCaption.loading", "anEmptyFile.empty-file",
            "deletedSinceTheIndex.deleted", "overTwoMegabytes.over-2mb", "aReadErrorWithTheLastIndexedVersion.error",
            "aiOffHasNoSparklePinsAndOneFootnote.ai-off", "aPastCommitReadsOnArchivalPaper.archival",
        ].map { screen + $0 })
        return list
    }()

    @Test func everyReaderPanelHasPictures() {
        let problems = snapshotProblems(Self.panelReferences, root: Self.root)
        #expect(problems.isEmpty, "\(problems)")
    }

    // MARK: The composed reader

    /// The full reader at both widths: the page of every element, the variants of type and paper.
    @Test func theComposedReaderIsPicturedAtBothWidths() {
        var pairs: [(String, SnapshotReference)] = []
        for width in [1440, 960] {
            for (suite, name) in [
                ("everyBlockKindAndInlineStyle-_", "elements"), ("editorialStyle-_", "editorial"), ("archivalPaper-_", "archival"),
                ("baseSize-_-base", "base-13"), ("baseSize-_-base", "base-21"),
            ] {
                pairs.append(("composed \(name)", Self.ref(Self.composed + "\(suite).\(name)-\(width)")))
            }
        }
        let problems = snapshotProblems(pairs, root: Self.root)
        #expect(problems.isEmpty, "\(problems)")
    }

    // MARK: PlumbDesign

    /// Every view PlumbDesign's components declare, with the picture that shows it.
    static let designReferences: [String: [String]] = [
        "KnowledgeCard": ["Cards/CardsTests/knowledgeCards.knowledge-cards"],
        // The health line (mark and words) is drawn only inside the knowledge card (pp-08).
        "DSHealthLabel": ["Cards/CardsTests/knowledgeCards.knowledge-cards"],
        "FindingCard": ["Cards/CardsTests/findingCardsFull.finding-cards"],
        "DismissedFindingsToggle": ["Cards/CardsTests/findingCardsCollapsedAndDismissed.finding-cards-collapsed"],
        "ValidityMark": ["Signals/SignalAtomsTests/validityMarks.validity"],
        "SeverityGlyph": ["Signals/SignalAtomsTests/severityAndFindingDots.severity"],
        "FreshnessDot": ["Signals/SignalAtomsTests/freshnessDotsAndRings.freshness"],
        "FreshnessRing": ["Signals/SignalAtomsTests/freshnessDotsAndRings.freshness"],
        "ClaimMarker": ["Signals/SignalAtomsTests/claimMarkersAndStacks.claims"],
        "ClaimMarkerStack": ["Signals/SignalAtomsTests/claimMarkersAndStacks.claims"],
        "EvidenceChip": ["Signals/SignalAtomsTests/evidenceChips.evidence"],
        "FindingDot": ["Signals/SignalAtomsTests/severityAndFindingDots.severity"],
        "EmptyState": ["Panels/PanelsTests/emptyStates.empty-states"],
        "FreshnessPopover": ["Panels/PanelsTests/freshnessPopoverDrifting.popover-drifting", "Panels/PanelsTests/freshnessPopoverFreshAndUnknown.popover-fresh-unknown"],
        "FreshnessIndicator": ["Panels/PanelsTests/freshnessPopoverDrifting.popover-drifting", "Panels/PanelsTests/freshnessPopoverFreshAndUnknown.popover-fresh-unknown"],
        "InspectorSection": ["Panels/PanelsTests/inspectorSections.inspector-sections"],
        "InspectorRow": ["Panels/PanelsTests/inspectorSections.inspector-sections"],
        "DocumentRow": ["Rows/DocumentRowTests/everyStateAt44.rows-44", "Rows/DocumentRowTests/compactAt28.rows-28"],
        "DSBasisStroke": ["Basis/BasisComponentTests/basisMarksInFourModes.basis-marks"],
        "DSBasisMark": ["Basis/BasisComponentTests/basisMarksInFourModes.basis-marks"],
        "DSHypothesisMark": ["Basis/BasisComponentTests/basisMarksInFourModes.basis-marks"],
        "DSIntentLabel": ["Basis/BasisComponentTests/intentLabelsInFourModes.intent"],
        "DSGlyphTile": ["Basis/BasisComponentTests/intentLabelsInFourModes.intent"],
        "DSPill": ["Basis/BasisComponentTests/pillVariantsInFourModes.pills"],
        "DSAuthorityBadge": ["Basis/BasisComponentTests/authorityBadgesInFourModes.authority"],
    ]

    /// The names of the public views declared under PlumbDesign/Components, read from the sources.
    static func declaredDesignViews() throws -> Set<String> {
        let folder = SnapshotRoot.tests().deletingLastPathComponent().appendingPathComponent("Sources/PlumbDesign/Components", isDirectory: true)
        let pattern = try Regex(#"public struct (\w+)(?:<[^>]*>)?\s*:\s*[^{]*\bView\b[^{]*\{"#)
        var names: Set<String> = []
        let enumerator = try #require(FileManager.default.enumerator(at: folder, includingPropertiesForKeys: nil))
        for case let url as URL in enumerator where url.pathExtension == "swift" {
            let text = try String(contentsOf: url, encoding: .utf8)
            for match in text.matches(of: pattern) {
                if let name = match.output[1].substring {
                    names.insert(String(name))
                }
            }
        }
        return names
    }

    @Test func everyDesignComponentHasPictures() throws {
        let declared = try Self.declaredDesignViews()
        #expect(declared.count >= 20, "the source scan found only \(declared.count) views")
        for name in declared.sorted() {
            #expect(Self.designReferences[name] != nil, "PlumbDesign view \(name) has no snapshot listed")
        }
        let pairs = Self.designReferences.flatMap { name, ids in
            ids.map { (name, Self.ref("PlumbDesignTests/Components/" + $0)) }
        }
        let problems = snapshotProblems(pairs, root: Self.root)
        #expect(problems.isEmpty, "\(problems)")
    }

    // MARK: The checker itself

    @Test func theCheckerFailsForAMissingModeAndForAMissingReference() throws {
        let temporary = FileManager.default.temporaryDirectory.appendingPathComponent("coverage-\(UUID().uuidString)", isDirectory: true)
        defer { try? FileManager.default.removeItem(at: temporary) }
        let reference = SnapshotReference("Suite/File/name.thing")
        for mode in DSSnapshotMode.allCases.dropLast() {
            let url = reference.url(in: temporary, mode: mode)
            try FileManager.default.createDirectory(at: url.deletingLastPathComponent(), withIntermediateDirectories: true)
            try Data([1, 2, 3]).write(to: url)
        }
        #expect(reference.missingModes(in: temporary) == [.reduceTransparency])
        let problems = snapshotProblems([("one", reference), ("two", SnapshotReference("Suite/File/absent.thing"))], root: temporary)
        #expect(problems.count == 2)
        #expect(problems[0].contains("reduceTransparency"))
        #expect(problems[1].contains("absent.thing"))
    }
}
