import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import SwiftUI
import Testing

/// The reader screen without chrome: header variants, every banner and every state, in the four modes.
@MainActor
@Suite("Reader screen snapshots")
struct ReaderScreenSnapshotTests {
    private let formatting = ReaderFormatting(
        locale: DSSnapshotEnvironment.locale, timeZone: DSSnapshotEnvironment.timeZone, now: DSSnapshotEnvironment.now
    )
    private static let screenSize = CGSize(width: 820, height: 560)
    private static let range = SourceRange(startLine: 1, startColumn: 1, endLine: 1, endColumn: 1, startOffset: 0, endOffset: 0)

    private func paper(_ views: [AnyView]) -> some View {
        VStack(alignment: .leading, spacing: DS.Space.xl) {
            ForEach(Array(views.enumerated()), id: \.offset) { $0.element }
        }
        .padding(DS.Space.xl)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.ds.bgReader)
    }

    // MARK: Header

    @Test func headerVariants() async throws {
        var plain = try await ScreenHarness.detail(DemoDocs.trimControl)
        plain.header.title = "Trim Control"
        plain.path = "docs/engine/TRIM_CONTROL.md"
        plain.header.words = 3120
        plain.header.readingMinutes = 12
        plain.header.tags = ["trim", "can"]
        plain.header.frontmatterCount = 0
        plain.clocks.validity = ValidityInfo(
            state: .verifiedCurrent, basis: .attested,
            verified: VerificationStamp(
                commit: "a83f21d9c0e4b7561234567890abcdef12345678", verifiedAt: Date(timeIntervalSince1970: 1_792_000_000),
                by: ActorInfo(kind: .human, name: "Mara", isYou: true)
            ),
            diverged: 0
        )
        // The demo document is drifting, and the header's sentence (pp-10) puts that first, which made all four
        // variants read the same. Start from a fresh page so each variant shows its own sentence.
        plain.clocks.freshness.band = .fresh
        plain.clocks.freshness.topReason = nil
        var never = plain
        never.clocks.validity = ValidityInfo(state: .unknown, basis: .inferred, diverged: 0)
        never.clocks.freshness.band = .unknown
        never.header.tags = []
        var drifted = plain
        drifted.clocks.validity.state = .drifted
        var withProperties = plain
        withProperties.header.frontmatterCount = 4
        let frontmatter = RenderFrontmatter(
            format: .yaml,
            range: Self.range,
            properties: [
                FrontmatterProperty(key: "status", value: "active", range: Self.range),
                FrontmatterProperty(key: "owner", value: "trim-team", range: Self.range),
                FrontmatterProperty(key: "last_verified", value: "2026-10-21", range: Self.range),
                FrontmatterProperty(key: "created_by", value: "Mara", range: Self.range),
            ]
        )
        // The page's checks have arrived (none at risk), so the sentence is about the page, not "Checking...".
        let ready = ReaderSentenceModel.Inputs(isReady: true)
        let models = [
            ReaderHeaderModel(detail: plain, frontmatter: nil, branch: "main", formatting: formatting, statements: ready),
            ReaderHeaderModel(detail: never, frontmatter: nil, branch: "main", formatting: formatting, statements: ready),
            ReaderHeaderModel(detail: drifted, frontmatter: nil, branch: "main", formatting: formatting, statements: ready),
            ReaderHeaderModel(detail: withProperties, frontmatter: frontmatter, branch: "main", formatting: formatting, statements: ready),
        ]
        #expect(models.map(\.sentence.kind) == [.upToDate, .notCheckedYet, .mayBeOutOfDate, .upToDate])
        assertDSSnapshot(
            of: paper(models.map { AnyView(ReaderHeader($0)) }).frame(width: 640),
            named: "header-variants", size: CGSize(width: 640, height: 560)
        )
    }

    @Test func theFrontmatterGridWhenOpen() async throws {
        let frontmatter = RenderFrontmatter(
            format: .yaml,
            range: Self.range,
            properties: [
                FrontmatterProperty(key: "title", value: "Trim Control", range: Self.range),
                FrontmatterProperty(key: "status", value: "active", range: Self.range),
                FrontmatterProperty(key: "tags", value: "[trim, can]", range: Self.range),
            ],
            error: FrontmatterError(message: "mapping values are not allowed here", line: 5)
        )
        var detail = try await ScreenHarness.detail(DemoDocs.trimControl)
        detail.header.frontmatterCount = 3
        let model = ReaderHeaderModel(detail: detail, frontmatter: frontmatter, formatting: formatting)
        assertDSSnapshot(
            of: paper([AnyView(ReaderPropertiesStrip(model: model, isExpanded: .constant(true)))]).frame(width: 640),
            named: "frontmatter-grid", size: CGSize(width: 640, height: 220)
        )
    }

    // MARK: Banners

    @Test func everyBanner() async throws {
        let successor = DocRef(docUID: "d_1", path: "ENGINE_ARCHITECTURE.md", title: "ENGINE_ARCHITECTURE.md")
        let banners = [
            Banner(kind: .superseded, successor: successor, since: Date(timeIntervalSince1970: 1_791_000_000)),
            Banner(kind: .historical, since: Date(timeIntervalSince1970: 1_791_000_000)),
            Banner(kind: .workingNotes),
            Banner(kind: .proposal),
            Banner(kind: .deleted, commit: "7c1d2e0aabbccdd"),
            Banner(kind: .otherBranch, branch: "feature/x"),
        ]
        var detail = try await ScreenHarness.detail(DemoDocs.trimControl)
        detail.banners = banners
        let actions = ReaderScreenActions(openSuccessor: { _ in }, compare: {}, showReferences: {})
        let models = ReaderBannerModel.models(detail: detail, state: .loaded, formatting: formatting)
        #expect(models.count == 6)
        let sheet = VStack(spacing: 0) {
            ForEach(models) { ReaderBanner($0, actions: actions) }
        }
        .frame(width: 900)
        assertDSSnapshot(of: sheet, named: "banners", size: CGSize(width: 900, height: 6 * 44))
    }

    // MARK: States

    @Test func loadedWithFrontmatterAndGutter() async throws {
        let harness = try ScreenHarness()
        await harness.open(DemoDocs.readerElements)
        #expect(harness.session.state == .loaded)
        await assertScreenSnapshot(harness.screen(), named: "loaded", size: Self.screenSize, expectsText: true)
    }

    @Test func supersededWithItsActions() async throws {
        let harness = try ScreenHarness()
        await harness.open("d_d0a6da3d92ef")
        let actions = ReaderScreenActions(openSuccessor: { _ in }, compare: {})
        await assertScreenSnapshot(harness.screen(actions: actions), named: "superseded", size: Self.screenSize, expectsText: true)
    }

    @Test func loadingIsAStaticCaption() async throws {
        let harness = try ScreenHarness()
        let held = AsyncStream<Void>.makeStream()
        await harness.backend.onGet { _ in
            for await _ in held.stream {}
            throw CancellationError()
        }
        await harness.backend.onRender { _ in
            for await _ in held.stream {}
            throw CancellationError()
        }
        let session = harness.session
        let opening = Task { await session.open(scope: DemoDocs.scope, docUID: DemoDocs.trimControl) }
        #expect(await waitUntil("loading") { session.state == .loading })
        await assertScreenSnapshot(harness.screen(), named: "loading", size: Self.screenSize, expectsText: false)
        session.close()
        held.continuation.finish()
        await opening.value
    }

    @Test func anEmptyFile() async throws {
        let harness = try ScreenHarness()
        try await harness.answerEmptyDocumentFinding()
        await harness.open(DemoDocs.empty)
        let findings = try #require(harness.session.panels?.findings)
        await findings.load()
        await assertScreenSnapshot(harness.screen(), named: "empty-file", size: Self.screenSize, expectsText: false)
    }

    @Test func deletedSinceTheIndex() async throws {
        let harness = try ScreenHarness()
        await harness.backend.onGet { params in
            var detail = try await FixtureReaderBackend().documentsGet(params)
            detail.readProblem = ReadProblem(kind: .deleted, shownFromCommit: "7c1d2e0aabbccdd", messageKey: "reader.problem.deleted")
            return detail
        }
        await harness.open(DemoDocs.trimReadme)
        #expect(harness.session.state.showsDeletedBanner)
        let models = ReaderBannerModel.models(detail: harness.session.detail, state: harness.session.state, formatting: formatting)
        #expect(models.map(\.kind) == [.deleted])
        let actions = ReaderScreenActions(showReferences: {})
        await assertScreenSnapshot(harness.screen(actions: actions), named: "deleted", size: Self.screenSize, expectsText: true)
    }

    @Test func overTwoMegabytes() async throws {
        let harness = try ScreenHarness()
        await harness.open(DemoDocs.overTwoMB)
        #expect(harness.session.state == .tooLarge)
        let source = try #require(harness.session.panels?.source)
        await source.load()
        #expect(!source.items.isEmpty)
        await assertScreenSnapshot(harness.screen(), named: "over-2mb", size: Self.screenSize, expectsText: false)
    }

    @Test func aReadErrorWithTheLastIndexedVersion() async throws {
        let harness = try ScreenHarness()
        await harness.open(DemoDocs.vendorEvaluation)
        guard case .error = harness.session.state else {
            Issue.record("expected the error state, got \(harness.session.state)")
            return
        }
        let actions = ReaderScreenActions(locate: {})
        await assertScreenSnapshot(harness.screen(actions: actions), named: "error", size: Self.screenSize, expectsText: harness.session.document != nil)
    }

    @Test func aiOffHasNoSparklePinsAndOneFootnote() async throws {
        let harness = try ScreenHarness(aiAvailable: false)
        await harness.open(DemoDocs.trimReadme)
        #expect(harness.session.aiOffFootnote != nil)
        #expect(!harness.session.visibleOverlays.contains { $0.basis == .hypothesis })
        await assertScreenSnapshot(harness.screen(), named: "ai-off", size: Self.screenSize, expectsText: true)
    }

    @Test func aPastCommitReadsOnArchivalPaper() async throws {
        let harness = try ScreenHarness(context: RenderContext(archival: true))
        await harness.open(DemoDocs.trimReadme)
        await assertScreenSnapshot(harness.screen(), named: "archival", size: Self.screenSize, expectsText: true)
    }
}
