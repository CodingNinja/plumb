import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import Testing

@MainActor
@Suite("Reader screen models")
struct ReaderScreenModelTests {
    private let formatting = ReaderFormatting(
        locale: Locale(identifier: "en_GB"), timeZone: DSSnapshotEnvironment.timeZone, now: DSSnapshotEnvironment.now
    )

    private static let range = SourceRange(startLine: 1, startColumn: 1, endLine: 1, endColumn: 1, startOffset: 0, endOffset: 0)

    private func verified(by actor: ActorInfo, commit: String = "a83f21d9c0e4b7561234567890abcdef12345678") -> VerificationStamp {
        VerificationStamp(commit: commit, verifiedAt: Date(timeIntervalSince1970: 1_792_000_000), by: actor)
    }

    // MARK: Header

    @Test func theMetaLineIsPathBranchWordsMinutes() async throws {
        var detail = try await ScreenHarness.detail(DemoDocs.trimControl)
        detail.header.words = 3120
        detail.header.readingMinutes = 12
        let model = ReaderHeaderModel(detail: detail, frontmatter: nil, branch: "main", formatting: formatting)
        #expect(model.metaParts == [detail.path, "main", "3,120 words", "12 min"])
        #expect(model.metaLine == "\(detail.path) \u{00B7} main \u{00B7} 3,120 words \u{00B7} 12 min")
    }

    @Test func oneWordIsSingularAndAMissingBranchIsLeftOut() async throws {
        var detail = try await ScreenHarness.detail(DemoDocs.trimControl)
        detail.header.words = 1
        detail.header.readingMinutes = 1
        let model = ReaderHeaderModel(detail: detail, frontmatter: nil, formatting: formatting)
        #expect(model.metaParts == [detail.path, "1 word", "1 min"])
    }

    @Test func theScopeNamesTheBranchWhenTheScreenIsNotTold() async throws {
        var detail = try await ScreenHarness.detail(DemoDocs.trimControl)
        detail.scope = Scope(repoID: detail.scope.repoID, kind: detail.scope.kind, name: "feature/x")
        let model = ReaderHeaderModel(detail: detail, frontmatter: nil, formatting: formatting)
        #expect(model.metaParts.contains("feature/x"))
    }

    @Test func theSealNamesDateCommitAndWho() async throws {
        let you = ActorInfo(kind: .human, name: "Mara", isYou: true)
        let other = ActorInfo(kind: .human, name: "Jonas Berg")
        var detail = try await ScreenHarness.detail(DemoDocs.trimControl)
        detail.clocks.validity = ValidityInfo(state: .verifiedCurrent, basis: .attested, verified: verified(by: you), diverged: 0)
        #expect(ReaderHeaderModel(detail: detail, frontmatter: nil, formatting: formatting).seal.text == "Verified 14 Oct \u{00B7} a83f21d \u{00B7} by you")
        detail.clocks.validity = ValidityInfo(state: .drifted, basis: .attested, verified: verified(by: other), diverged: 2)
        let seal = ReaderHeaderModel(detail: detail, frontmatter: nil, formatting: formatting).seal
        #expect(seal.text == "Verified 14 Oct \u{00B7} a83f21d \u{00B7} by Jonas Berg")
        #expect(seal.validity == .drifted)
    }

    @Test func noVerificationHasNoSealText() async throws {
        var detail = try await ScreenHarness.detail(DemoDocs.trimControl)
        detail.clocks.validity = ValidityInfo(state: .unknown, basis: .inferred, diverged: 0)
        let seal = ReaderHeaderModel(detail: detail, frontmatter: nil, formatting: formatting).seal
        #expect(seal.text == nil)
        #expect(seal.validity == .unknown)
    }

    @Test func theIntentLifecycleAndAuthorityMapToTheDesignSystem() async throws {
        let detail = try await ScreenHarness.detail(DemoDocs.trimControl)
        let model = ReaderHeaderModel(detail: detail, frontmatter: nil, formatting: formatting)
        #expect(model.intentFamily == DSIntentFamily(detail.header.intent.family))
        #expect(model.intentTitle == ReaderScreenText.intentTitle(detail.header.intent.intent))
        #expect(model.lifecycle?.value == DSLifecycle(detail.header.lifecycle.lifecycle))
        #expect(model.tags == detail.header.tags)
        #expect(model.authority?.value == DSAuthority(detail.header.authority))
    }

    @Test func everyKnownIntentAndLifecycleHasWords() {
        for intent in [Intent.readme, .architecture, .designProposal, .decision, .specification, .apiReference, .guideSetup, .plan, .todo, .investigation, .sessionNotes, .agentInstructions, .changelog, .meetingNotes, .testDocs, .research, .policy, .generatedReference, .lfsPointer, .other] {
            let title = ReaderScreenText.intentTitle(intent)
            #expect(!title.hasPrefix("reader.intent."), "no title for \(intent.rawValue)")
        }
        #expect(ReaderScreenText.intentTitle(Intent(rawValue: "from_the_future")) == "Document")
        for lifecycle in DSLifecycle.allCases {
            #expect(!ReaderScreenText.lifecycleTitle(lifecycle).hasPrefix("reader.lifecycle."))
        }
    }

    // MARK: Properties

    @Test func chipsFollowTheDocumentedOrderAndTheGridKeepsFileOrder() async throws {
        let detail = try await ScreenHarness.detail(DemoDocs.readerElements)
        func property(_ key: String, _ value: String) -> FrontmatterProperty {
            FrontmatterProperty(key: key, value: value, range: Self.range)
        }
        let frontmatter = RenderFrontmatter(
            format: .yaml,
            range: Self.range,
            properties: [property("created_by", "Cursor"), property("owner", "trim"), property("status", "active"), property("tags", "[trim, can]")]
        )
        let model = ReaderHeaderModel(detail: detail, frontmatter: frontmatter, formatting: formatting)
        #expect(model.properties.map(\.key) == ["status", "tags", "created_by"])
        #expect(model.frontmatterEntries.map(\.key) == ["created_by", "owner", "status", "tags"])
        #expect(model.frontmatterCount == Int(detail.header.frontmatterCount))
        #expect(model.hasProperties)
    }

    @Test func noFrontmatterMeansNoPropertiesStrip() async throws {
        let detail = try await ScreenHarness.detail(DemoDocs.trimControl)
        let model = ReaderHeaderModel(detail: detail, frontmatter: nil, formatting: formatting)
        #expect(!model.hasProperties)
        #expect(model.properties.isEmpty)
    }

    @Test func theDisclosureNamesTheKeyCount() {
        #expect(ReaderPropertiesStrip.disclosureTitle(count: 6, expanded: false) == "Show frontmatter (6 keys)")
        #expect(ReaderPropertiesStrip.disclosureTitle(count: 1, expanded: false) == "Show frontmatter (1 key)")
        #expect(ReaderPropertiesStrip.disclosureTitle(count: 6, expanded: true) == "Hide frontmatter (6 keys)")
    }

    // MARK: Banners

    @Test func theSupersededBannerNamesTheSuccessorAndItsDate() async throws {
        let successor = DocRef(docUID: "d_1", path: "ENGINE_ARCHITECTURE.md", title: "ENGINE_ARCHITECTURE.md")
        let banner = Banner(kind: .superseded, successor: successor, since: Date(timeIntervalSince1970: 1_791_000_000))
        let models = ReaderBannerModel.models(detail: try await detail(banners: [banner]), state: .loaded, formatting: formatting)
        #expect(models.map(\.kind) == [.superseded])
        #expect(models[0].text == "ENGINE_ARCHITECTURE.md replaced this document on 3 Oct. You're reading the old one.")
        #expect(models[0].successor == successor)
    }

    @Test func eachOtherBannerSaysWhatTheSpecSays() async throws {
        let banners = [
            Banner(kind: .historical),
            Banner(kind: .workingNotes),
            Banner(kind: .proposal),
            Banner(kind: .deleted, commit: "7c1d2e0aabbccdd"),
            Banner(kind: .otherBranch, branch: "feature/x"),
        ]
        let models = ReaderBannerModel.models(detail: try await detail(banners: banners), state: .loaded, formatting: formatting)
        #expect(models.map(\.kind) == [.historical, .workingNotes, .proposal, .deleted, .otherBranch])
        #expect(models.map(\.text) == [
            "This records how things were, not how they are.",
            "These are working notes: ideas to check, not guidance.",
            "This describes how it is meant to work.",
            "This document was deleted in commit 7c1d2e0. You're reading its last version.",
            "Exists only on feature/x",
        ])
    }

    @Test func aBannerKindThisBuildDoesNotKnowIsLeftOut() async throws {
        let models = ReaderBannerModel.models(
            detail: try await detail(banners: [Banner(kind: BannerKind(rawValue: "from_the_future")), Banner(kind: .proposal)]),
            state: .loaded,
            formatting: formatting
        )
        #expect(models.map(\.kind) == [.proposal])
    }

    @Test func aDeletedDocumentAlwaysCarriesTheDeletedBannerOnce() async throws {
        let state = ReaderState.deletedSinceIndex(LastIndexedVersion(commit: "7f3a9c1d2e4b5a6071"))
        let without = ReaderBannerModel.models(detail: try await detail(banners: []), state: state, formatting: formatting)
        #expect(without.map(\.text) == ["This document was deleted in commit 7f3a9c1. You're reading its last version."])
        let with = ReaderBannerModel.models(detail: try await detail(banners: [Banner(kind: .deleted, commit: "7f3a9c1d2e4b5a6071")]), state: state, formatting: formatting)
        #expect(with.count == 1)
        #expect(ReaderBannerModel.models(detail: nil, state: .deletedSinceIndex(LastIndexedVersion(commit: nil)), formatting: formatting).map(\.text) == ["This document was deleted. You're reading its last version."])
    }

    // MARK: Session states

    @Test func aSupersededFixtureShowsItsBannerWithTheSuccessor() async throws {
        let harness = try ScreenHarness()
        await harness.open("d_d0a6da3d92ef")
        let models = ReaderBannerModel.models(detail: harness.session.detail, state: harness.session.state, formatting: formatting)
        #expect(models.map(\.kind) == [.superseded])
        #expect(models[0].successor != nil)
    }

    @Test func theEmptyFileFindingComesFromTheFindingsList() async throws {
        let harness = try ScreenHarness()
        try await harness.answerEmptyDocumentFinding()
        await harness.open(DemoDocs.empty)
        #expect(harness.session.state == .emptyFile)
        let findings = try #require(harness.session.panels?.findings)
        await findings.load()
        #expect(findings.items.map(\.ruleID) == ["quality.empty_document"])
    }

    private func detail(banners: [Banner]) async throws -> DocumentDetail {
        try await ScreenHarness.detail(DemoDocs.trimControl) { $0.banners = banners }
    }
}
