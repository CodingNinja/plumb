import Foundation
@testable import PlumbDesign
import PlumbSnapshotSupport
import SwiftUI
import Testing

private let now = Date(timeIntervalSince1970: 1_792_746_000)
private let source = HypothesisSource(model: "apple-fm-3b", promptVersion: 2, date: now.addingTimeInterval(-86400))

private func card(
    summarySource: HypothesisSource? = nil,
    hypothesisOnly: Bool = false,
    freshness: DSFreshnessBand = .fresh,
    validity: DSValidity = .verifiedCurrent,
    authority: DSAuthority = .sourceOfTruth,
    relationships: [String] = ["Implements 3", "Superseded by ADR-12"]
) -> KnowledgeCardModel {
    KnowledgeCardModel(
        title: "Event ingestion architecture",
        summary: "How the daemon ingests repository events, orders them per document and fans them out to the reader, the map and the findings engine without losing a change.",
        summarySource: summarySource, intentTitle: "Architecture", family: .reference, symbol: .architecture,
        intentHypothesisOnly: hypothesisOnly, freshness: freshness, validity: validity, authority: authority,
        relationships: relationships, meta: "Updated 3 w · 2 findings"
    )
}

private func finding(
    severity: DSSeverity = .high,
    state: FindingCardState = .confirmed,
    hypothesis: HypothesisSource? = nil,
    evidence: [FindingEvidence]? = nil,
    annotation: Bool = false
) -> FindingCardModel {
    FindingCardModel(
        severity: severity, state: state,
        title: "Broken anchor in the ingestion guide",
        description: "The heading this link points at no longer exists.",
        evidence: evidence ?? [FindingEvidence(.file, "docs/guide.md:42"), FindingEvidence(.anchor, "#event-order", changedSinceVerification: true)],
        snippet: FindingSnippet(
            firstLineNumber: 41, lines: ["Events are ordered per document.", "See [ordering](#event-order) for the rules.", "Cross-document order is not guaranteed."],
            span: .init(line: 1, characters: 4 ..< 28)
        ),
        detectedAt: now.addingTimeInterval(-2 * 3600), hypothesis: hypothesis, isAnnotation: annotation
    )
}

@Suite("Cards: logic")
@MainActor
struct CardsLogicTests {
    @Test func knowledgeCardMetricsAndSentence() {
        #expect((KnowledgeCard.minWidth, KnowledgeCard.maxWidth, KnowledgeCard.padding, KnowledgeCard.topRuleHeight) == (240, 320, 16, 2))
        #expect(card().spokenLabel.hasPrefix("Event ingestion architecture, architecture document, How the daemon"))
        #expect(card().spokenLabel.hasSuffix("up to date, source of truth, Updated 3 w · 2 findings"))
        #expect(card(summarySource: source).spokenLabel.contains("Suggested by AI (apple-fm-3b, on this Mac), not checked yet"))
        #expect(card(authority: .current, relationships: []).spokenLabel.contains("source of truth") == false)
    }

    @Test func aiFindingWithoutEvidenceIsNeverRendered() {
        #expect(!finding(hypothesis: source, evidence: []).isRenderable)
        #expect(finding(hypothesis: source).isRenderable)
        #expect(finding(evidence: []).isRenderable)
    }

    @Test func suspectedAndAIUseTheHypothesisGrammar() {
        #expect(finding(hypothesis: source).isSuspected)
        #expect(finding(state: .suspected).isSuspected)
        #expect(!finding(state: .confirmed).isSuspected)
        #expect(finding(hypothesis: source).shownDescription == "Possibly the heading this link points at no longer exists.")
        #expect(finding(state: .suspected).shownDescription.hasPrefix("Possibly the heading"))
        #expect(finding().shownDescription == "The heading this link points at no longer exists.")
        var already = finding(state: .suspected)
        already.description = "Possibly stale."
        #expect(already.shownDescription == "Possibly stale.")
        var acronym = finding(state: .suspected)
        acronym.description = "API changed."
        #expect(acronym.shownDescription == "Possibly API changed.")
    }

    @Test func statesCollapseAsSpecified() {
        #expect(FindingCardState.allCases.filter(\.collapsesByDefault) == [.historical, .intentional, .dismissed, .verified])
        #expect(Set(FindingCardState.allCases.map(\.word)).count == 7)
    }

    @Test func onlySuppliedActionsRender() {
        #expect(FindingCardActions().supplied.isEmpty)
        let some = FindingCardActions(open: {}, dismiss: {})
        #expect(some.supplied.map(\.title) == ["Show in document", "Dismiss"])
        let all = FindingCardActions(open: {}, copyFixPrompt: {}, markIntentional: {}, dismiss: {})
        #expect(all.supplied.map(\.title) == ["Show in document", "Copy for an AI Assistant", "Mark intentional…", "Dismiss"])
    }

    @Test func findingSentenceAndDetectedAge() {
        let label = finding().spokenLabel(now: now)
        #expect(label == "Fix soon, checked, Broken anchor in the ingestion guide, The heading this link points at no longer exists., 2 evidence references, Found 2 hours ago")
        #expect(DismissedFindingsToggle.title(count: 3, isShown: false) == "Show 3 dismissed")
        #expect(DismissedFindingsToggle.title(count: 3, isShown: true) == "Hide dismissed")
    }

    @Test func snippetKeepsThreeLinesAndClampsTheSpan() {
        let long = FindingSnippet(firstLineNumber: 1, lines: ["a", "b", "c", "d"], span: .init(line: 0, characters: 0 ..< 99))
        #expect(long.lines.count == 3)
        let attributed = long.attributed(line: 0, tint: .red)
        #expect(attributed.runs.contains { $0.backgroundColor != nil })
        #expect(!long.attributed(line: 1, tint: .red).runs.contains { $0.backgroundColor != nil })
        let outside = FindingSnippet(firstLineNumber: 1, lines: ["abc"], span: .init(line: 0, characters: 7 ..< 9))
        #expect(!outside.attributed(line: 0, tint: .red).runs.contains { $0.backgroundColor != nil })
    }

    @Test func focusRingFollowsTheConcentricRadius() {
        #expect(DSFocusRing.width == 3 && DSFocusRing.outset == 2)
        #expect(DSFocusRing.innerRadius(for: DS.Radius.l) == 16)
        #expect(DSFocusRing.outerRadius(for: DS.Radius.l) == 19)
    }
}

@Suite("Cards: snapshots")
@MainActor
struct CardsSnapshotTests {
    private func board(@ViewBuilder _ content: () -> some View) -> some View {
        content().padding(DS.Space.xl).frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading).background(Color.ds.bgContent)
    }

    @Test func knowledgeCards() {
        let view = board {
            VStack(alignment: .leading, spacing: DS.Space.xl) {
                HStack(alignment: .top, spacing: DS.Space.xl) {
                    KnowledgeCard(card(), quickLook: {})
                    KnowledgeCard(card(), quickLook: {}).forcing(hover: true)
                }
                HStack(alignment: .top, spacing: DS.Space.xl) {
                    KnowledgeCard(card(summarySource: source, hypothesisOnly: true, authority: .current, relationships: []))
                    KnowledgeCard(card(freshness: .stale, validity: .evidenceBroken, authority: .superseded, relationships: []))
                }
                KnowledgeCard(card(authority: .current, relationships: []), quickLook: {}).forcing(focus: true)
            }
        }
        assertDSSnapshot(of: view, named: "knowledge-cards", size: CGSize(width: 740, height: 780))
    }

    @Test func findingCardsFull() {
        let actions = FindingCardActions(open: {}, copyFixPrompt: {}, markIntentional: {}, dismiss: {})
        let view = board {
            VStack(alignment: .leading, spacing: DS.Space.l) {
                FindingCard(finding(), now: now, actions: actions)
                FindingCard(finding(severity: .medium, hypothesis: source), now: now, actions: FindingCardActions(open: {}, dismiss: {}))
                FindingCard(finding(severity: .low, annotation: true), now: now)
                FindingCard(finding(state: .suspected), now: now, actions: FindingCardActions(open: {})).forcing(focus: true)
            }
            .frame(width: 460)
        }
        assertDSSnapshot(of: view, named: "finding-cards", size: CGSize(width: 520, height: 960))
    }

    @Test func findingCardsCollapsedAndDismissed() {
        let view = board {
            VStack(alignment: .leading, spacing: DS.Space.s) {
                FindingCard(finding(severity: .medium, state: .intentional), now: now)
                FindingCard(finding(severity: .low, state: .historical), now: now)
                FindingCard(finding(severity: .high, state: .verified), now: now)
                FindingCard(finding(severity: .high, state: .dismissed), now: now)
                FindingCard(finding(severity: .high, state: .intentional), now: now, isExpanded: true)
                DismissedFindingsToggle(count: 3, isShown: .constant(false))
            }
            .frame(width: 460)
        }
        assertDSSnapshot(of: view, named: "finding-cards-collapsed", size: CGSize(width: 520, height: 520))
    }
}
