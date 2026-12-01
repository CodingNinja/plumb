import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import Testing

/// What the inspector says, without drawing it: section order, sentences, groups, hashes, tiers.
@Suite("Inspector models")
struct InspectorModelTests {
    private let format = InspectorFixtures.format

    // MARK: About

    @Test func richDocumentShowsEverySectionInTheFixedOrder() {
        let model = InspectorAboutModel(detail: InspectorFixtures.richDetail, overlays: InspectorFixtures.overlays, format: format)
        #expect(model.shownKinds == [.freshness, .authority, .claims, .findings, .references, .implementation, .history, .provenance])
        let order = InspectorSectionKind.allCases
        #expect(model.shownKinds == order.filter(model.shownKinds.contains), "the stack follows InspectorSectionKind's fixed order")
    }

    @Test func aDocumentWithNoDataShowsNoEmptyShells() {
        let model = InspectorAboutModel(detail: InspectorFixtures.bareDetail, overlays: [], format: format)
        #expect(model.claims == nil)
        #expect(model.findings == nil)
        #expect(model.references == nil)
        #expect(model.implementation == nil)
        #expect(model.history == nil)
        #expect(model.provenance == nil)
        #expect(model.shownKinds == [.freshness, .authority])
    }

    @Test func freshnessCarriesTheRingTopReasonAndASumThatAgrees() throws {
        let model = InspectorAboutModel(detail: InspectorFixtures.richDetail, overlays: [], format: format)
        let section = try #require(model.freshness)
        #expect(section.bandWord == "Drifting")
        #expect(section.topReason == "8 of 11 dependencies changed since 13 Nov")
        #expect(section.ageText == "modified 3 weeks ago")
        #expect(section.popover.score == 57)
        #expect(section.popover.agreesWithReportedScore)
        #expect(section.popover.aiSignals.count == 1, "the unscored AI line is listed, never scored")
        #expect(section.popover.monitoring?.text == "updated after 8 of 10 past changes to Engine Trim")
        #expect(section.popover.listsAge)
    }

    @Test func validityNamesTheStateTheReasonAndTheLastVerification() throws {
        let detail = InspectorFixtures.richDetail
        let section = try #require(InspectorAboutModel(detail: detail, overlays: [], format: format).freshness)
        let day = format.day(InspectorFixtures.ago(days: 12))
        #expect(section.validityText == "Evidence broken \u{00B7} 1 referenced symbol is missing (last verified a83f21d \u{00B7} \(day))")
        #expect(section.validity == .evidenceBroken)

        var current = detail.clocks.validity
        current.state = .verifiedCurrent
        current.reason = nil
        #expect(InspectorAboutModel.validityText(current, format) == "Verified a83f21d \u{00B7} \(day)")
        current.verified = nil
        current.state = .unknown
        #expect(InspectorAboutModel.validityText(current, format) == "Never verified")
    }

    @Test func authorityShowsTheBadgeBasisAndSignedReasons() throws {
        let section = try #require(InspectorAboutModel(detail: InspectorFixtures.richDetail, overlays: [], format: format).authority)
        #expect(section.authority == .sourceOfTruth)
        #expect(section.word == "Source of truth")
        #expect(section.reasons.map(\.weight) == ["+30", "+15"])
        #expect(section.reasons.map(\.basis) == [.observed, .inferred])
        var contested = InspectorFixtures.richDetail.header.authority
        contested.contested = true
        #expect(InspectorAboutModel.authoritySection(contested)?.authority == .contested)
    }

    @Test func signedWeightsUseATrueMinus() {
        #expect(PanelsSigned.text(-15) == "\u{2212}15")
        #expect(PanelsSigned.text(2.5) == "+2.5")
        #expect(PanelsSigned.text(0) == "+0")
    }

    @Test func claimsCountEachStateOnceAndSayHowManyAreSupported() throws {
        var overlays = InspectorFixtures.overlays
        overlays.append(overlays[0]) // the same claim pinned twice counts once
        let section = try #require(InspectorAboutModel(detail: InspectorFixtures.richDetail, overlays: overlays, format: format).claims)
        #expect(section.total == 30)
        #expect(section.supported == 27)
        #expect(section.rows.map(\.state) == [.supported, .evidenceChanged, .unsupported, .aiUnchecked])
        #expect(section.rows.map(\.count) == [24, 3, 2, 1])
    }

    @Test func findingsSectionCountsSeveritiesFromThePins() throws {
        let section = try #require(InspectorAboutModel(detail: InspectorFixtures.richDetail, overlays: InspectorFixtures.overlays, format: format).findings)
        #expect(section.count == 2)
        #expect(section.rows.map(\.severity) == [.high, .low])
    }

    @Test func provenanceListsWhoWhatAndWhen() throws {
        let section = try #require(InspectorAboutModel(detail: InspectorFixtures.richDetail, overlays: [], format: format).provenance)
        #expect(section.createdByText == "Claude Code")
        #expect(section.createdBy?.glyph == .agent)
        #expect(section.commit == "4b1e0c2")
        #expect(section.informedBy.map(\.title) == ["Trim calibration", "CAN protocol"])
        #expect(section.decisions == ["ADR-7 Per-document ordering"])
        #expect(section.supersedes.map(\.docUID) == ["d_old"])
        #expect(section.supersededBy == nil)
        #expect(section.verified?.hasSuffix("a83f21d \u{00B7} by you") == true)
        let human = InspectorAboutModel.provenanceSection(
            DocumentProvenance(createdBy: InspectorFixtures.you, informedBy: [], recordsDecisions: [], supersedes: []),
            format
        )
        #expect(human.createdByText == "You")
        #expect(human.createdBy?.glyph == .human)
    }

    @Test func historySectionNamesTheLastChange() throws {
        let section = try #require(InspectorAboutModel(detail: InspectorFixtures.richDetail, overlays: [], format: format).history)
        #expect(section.count == 9)
        #expect(section.lastChange == "9f0e2b1 \u{00B7} 3 weeks ago")
    }

    // MARK: Links

    @Test func connectionsGroupByDirectionThenKindWithTiersAsBases() throws {
        let groups = InspectorConnectionGroups(InspectorFixtures.connections)
        #expect(groups.directions.map(\.direction) == [.out, .in])
        #expect(groups.directions.map(\.title) == ["Links to", "Linked from"])
        let out = try #require(groups.directions.first)
        #expect(out.kinds.map(\.kind) == [.link, .implements, .related, .mention])
        #expect(out.count == 6)
        let links = try #require(out.kinds.first)
        #expect(links.entries.map(\.broken) == [false, true], "a missing file is marked broken")
        #expect(links.entries[0].docUID == "d_cal")
        let implements = try #require(out.kinds.dropFirst().first)
        #expect(implements.entries.map(\.basis) == [.observed, .inferred])
        #expect(implements.entries.map(\.tierWord) == ["written in the text", "from the project's layout"])
        #expect(implements.entries.allSatisfy { $0.docUID == nil })
        #expect(out.kinds[2].entries[0].basis == .hypothesis)
        #expect(out.kinds[2].entries[0].spoken == "Gateway, by similar meaning, hypothesis")
        #expect(links.entries[1].spoken == "docs/engine/TRIM_GONE.md, written in the text, observed, broken")
        #expect(groups.directions[1].count == 2)
    }

    @Test func tiersMapOneToOneToBases() {
        #expect(RelationshipTier.direct.presentationBasis == .observed)
        #expect(RelationshipTier.structural.presentationBasis == .inferred)
        #expect(RelationshipTier.semantic.presentationBasis == .hypothesis)
    }

    @Test func noConnectionsMeansNoGroups() {
        #expect(InspectorConnectionGroups([]).isEmpty)
    }

    // MARK: History

    @Test func historyRowsMarkTheVersionOnScreen() {
        let rows = InspectorFixtures.commits()
        #expect(rows.map(\.isCurrent) == [true, false, false])
        #expect(rows.map(\.change) == [nil, nil, "Added"])
        #expect(rows[0].added == "+14")
        #expect(rows[0].removed == "\u{2212}3")
        #expect(rows[0].actorText == "Claude Code")
        #expect(rows[1].actorText == "you")
        #expect(rows[1].spoken.contains("a83f21d"))
        #expect(rows[0].spoken.hasSuffix("current version"))
    }

    // MARK: Findings

    @Test func findingStatesMapToCardStatesAndDismissedOnesAreSeparate() {
        #expect(FindingCardState(.intentionalException) == .intentional)
        #expect(FindingCardState(.verifiedCorrect) == .verified)
        #expect(FindingCardState(.suppressed) == .dismissed)
        #expect(FindingCardState(.dismissed).isDismissedKind)
        #expect(!FindingCardState(.confirmed).isDismissedKind)
    }

    @Test func aFindingCardTakesItsHypothesisFromTheDerivationAndKeepsItsEvidence() {
        let observed = FindingCardModel(row: InspectorFixtures.findings[0], detail: nil)
        #expect(!observed.isAI)
        #expect(observed.severity == .high)
        #expect(observed.evidence.map(\.text) == ["docs/guide.md:42", "#persist"])
        #expect(observed.evidence[1].changedSinceVerification)
        let ai = FindingCardModel(row: InspectorFixtures.findings[1], detail: nil)
        #expect(ai.isAI)
        #expect(ai.hypothesis?.model == "apple-fm-3b")
        #expect(ai.hypothesis?.promptVersion == 2)
        #expect(ai.isRenderable)
    }

    @Test func anAIFindingWithoutEvidenceIsNotRenderable() {
        let row = InspectorFixtures.findingRow("f9", "Unfounded", state: .suspected, basis: .hypothesis, evidence: [])
        #expect(!FindingCardModel(row: row, detail: nil).isRenderable)
    }

    // MARK: Lock

    @Test func theLockfileShowsCommitHashesAndWhichDiverged() throws {
        let lock = try #require(InspectorLockModel(InspectorFixtures.lockInfo, format: format))
        #expect(lock.header.hasPrefix("Verified a83f21d \u{00B7} "))
        #expect(lock.header.hasSuffix(" \u{00B7} by you"))
        #expect(lock.note == "Checked against the bench capture")
        #expect(lock.entries.count == 4)
        #expect(lock.divergedCount == 1)
        let symbol = lock.entries[1]
        #expect(symbol.diverged)
        #expect(symbol.hash == "sig 2a90b4d body 91de77a")
        #expect(symbol.currentHash == "c3a1f0e")
        #expect(symbol.spoken.hasSuffix("changed since it was verified"))
        #expect(lock.entries[0].hash == "7f82a1c")
        #expect(lock.entries[0].currentHash == nil)
        #expect(lock.entries[3].basis == .inferred)
    }

    @Test func noLockfileMeansNothingWasLocked() {
        var info = InspectorFixtures.lockInfo
        info.lockfile = nil
        #expect(InspectorLockModel(info, format: format) == nil)
    }

    // MARK: Strings

    @Test func theCatalogHoldsEveryStringTheCodeAsksFor() throws {
        let sources = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
            .appendingPathComponent("Sources/PlumbRender")
        let catalogData = try Data(contentsOf: sources.appendingPathComponent("Resources/ReaderInspector.xcstrings"))
        let catalog = try #require(JSONSerialization.jsonObject(with: catalogData) as? [String: Any])
        let strings = try #require(catalog["strings"] as? [String: [String: Any]])
        let folder = sources.appendingPathComponent("Reader/Inspector")
        let pattern = try NSRegularExpression(pattern: #"InspectorText\.(?:string|format)\(\s*"([^"]+)",\s*"((?:[^"\\]|\\.)*)""#)
        var asked = 0
        for file in try FileManager.default.contentsOfDirectory(at: folder, includingPropertiesForKeys: nil) where file.pathExtension == "swift" {
            let text = try String(contentsOf: file, encoding: .utf8)
            for match in pattern.matches(in: text, range: NSRange(text.startIndex..., in: text)) {
                let key = try String(text[#require(Range(match.range(at: 1), in: text))])
                // A key built from a name (`"wording.\\(name)"`, pp-19's two-register pairs) is checked by ReaderWording's own tests.
                if key.contains("\\(") { continue }
                var fallback = try String(text[#require(Range(match.range(at: 2), in: text))])
                for scalar in ["\\u{00B7}": "\u{00B7}", "\\u{2026}": "\u{2026}", "\\u{2212}": "\u{2212}", "\\u{2192}": "\u{2192}"] {
                    fallback = fallback.replacingOccurrences(of: scalar.key, with: scalar.value)
                }
                let entry = try #require(strings[key], "\(key) is missing from ReaderInspector.xcstrings")
                let localizations = entry["localizations"] as? [String: Any]
                let value = ((localizations?["en"] as? [String: Any])?["stringUnit"] as? [String: Any])?["value"] as? String
                #expect(value == fallback, "\(key)")
                asked += 1
            }
        }
        #expect(asked > 80)
    }
}
