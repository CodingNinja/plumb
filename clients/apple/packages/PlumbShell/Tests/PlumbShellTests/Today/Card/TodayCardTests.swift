import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbShell
import Testing

/// What the Today card parts decide, before any pixel: the provenance line, the prompt number and the evidence chips.
@MainActor
@Suite("Today card parts")
struct TodayCardTests {
    @Test("provenance names the actor and branch")
    func provenance() {
        #expect(TodayCardExtras(actorName: "Claude Code", branch: "agent/ledger").provenanceText == "Created by Claude Code · branch agent/ledger")
        #expect(TodayCardExtras(actorName: "Jordan").provenanceText == "Created by Jordan")
        #expect(TodayCardExtras.none.provenanceText == nil)
    }

    @Test("prompt version is the number after the last @")
    func promptNumber() {
        func data(_ version: String) -> HypothesisData {
            HypothesisData(text: "t", model: "m", promptVersion: version, generatedAt: .distantPast)
        }
        #expect(data("adjudicate@3").promptNumber == 3)
        #expect(data("v12").promptNumber == 12)
        #expect(data("none").promptNumber == 0)
    }

    @Test("chips are read from commit ids and file paths in an evidence sentence")
    func chips() {
        let chips = TodayCardEvidence.chips(in: "v1 references invoice_builder.ts, deleted in c41e9a0 (see docs/a.md).")
        #expect(chips == [FindingEvidence(.file, "invoice_builder.ts"), FindingEvidence(.commit, "c41e9a0"), FindingEvidence(.file, "docs/a.md")])
        #expect(TodayCardEvidence.chips(in: "no references here, version 1.2 and deadbeef-word").isEmpty)
        #expect(TodayCardEvidence.chips(in: "deadbeef is not a commit but 1234567 is not hex-with-letters").isEmpty)
    }

    @Test("Confirm from iPhone keeps the daemon's request text verbatim")
    func phoneText() async throws {
        let fixtures = try await TodayCardFixtures.load()
        let item = try #require(fixtures.fixtures.item(kind: .confirmFromPhone))
        let (data, _) = try fixtures.card(.confirmFromPhone, layer: .card)
        #expect(data.phone?.text == item.phone?.text)
        #expect(data.phone?.text.isEmpty == false)
    }
}
