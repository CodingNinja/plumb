import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbShell
import Testing

/// Cards of every kind for the card tests: built from the committed fixtures (telltale's queue has every kind) and
/// completed with the pieces the wire view data does not carry (peeks, classification, pair, provenance).
struct TodayCardFixtures {
    let fixtures: TodayFixtureViewData

    static func load(hypothesesVisible: Bool? = nil) async throws -> TodayCardFixtures {
        try await TodayCardFixtures(fixtures: TodayFixtureViewData.load(hypothesesVisible: hypothesesVisible))
    }

    /// The excerpts of layer 3 (up to four are drawn).
    static let peeks: [PeekData] = [
        PeekData(
            label: "v2 §3", path: "docs/billing/ARCHITECTURE-v2.md", startLine: 41,
            lines: ["## Invoices", "Invoices are computed by LedgerService", "and stored once per period."], highlight: 42 ... 42
        ),
        PeekData(
            label: "v1 §4", path: "docs/billing/ARCHITECTURE.md", startLine: 58,
            lines: ["## Invoices", "Invoices are built in invoice_builder.ts", "on every request."], highlight: 59 ... 59
        ),
    ]

    static let hypothesis = HypothesisData(
        text: "v2 says the ledger service computes invoices",
        model: "on-device", promptVersion: "adjudicate@3",
        generatedAt: Date(timeIntervalSince1970: 1_761_209_520)
    )

    static let pair = DocumentData(docUID: "d_arch", path: "ARCHITECTURE.md", title: nil, authority: .sourceOfTruth)

    /// The card of the first item of `kind` at `layer`, with layer-2 and layer-3 content filled in.
    func card(_ kind: TodayItemKind, layer: TriageLayer, focused: Bool = true) throws -> (data: TodayCardData, extras: TodayCardExtras) {
        let item = try #require(fixtures.item(kind: kind))
        var data = fixtures.card(item, layer: layer, showsKeycaps: focused)
        data.peeks = Self.peeks
        var extras = TodayCardExtras(item: item, branch: "agent/ledger")
        extras.actorName = extras.actorName ?? "Claude Code"
        switch kind {
        case .newDocument:
            extras.classification = .init(family: .plan, symbol: .plan, title: "Plan", hypothesisOnly: data.hypothesis != nil)
        case .proposal:
            extras.actorName = "Codex"
            extras.rationale = "The CAN frame id changed in firmware 4.2; section 3 is stale."
        case .finding:
            extras.pair = Self.pair
            data.hypothesis = data.hypothesis ?? Self.hypothesis
            data.detail = "The document still describes the deleted gateway; the code now publishes events."
        case .conflict, .instructionConflict:
            extras.pair = Self.pair
        default:
            break
        }
        return (data, extras)
    }
}
