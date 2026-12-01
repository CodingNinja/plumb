import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

@MainActor
@Suite("Agent sessions list")
struct AgentSessionsModelTests {
    @Test func aBackendWithoutSessionsSaysSoInsteadOfShowingAnEmptyList() async {
        let model = AgentSessionsModel(repoID: "r1", backend: 0)
        #expect(model.phase == .loading)
        await model.load()
        #expect(model.phase == .unavailable)
        #expect(model.sessions.isEmpty)
    }
}

@Suite("Agent session receipt words")
struct AgentSessionsWordsTests {
    @Test func everyDetectionKindExplainsItself() {
        for kind in AgentDetection.allKnown {
            var r = AgentSessionsWordsTests.receipt()
            r.detection = kind
            #expect(!AgentSessionsText.detectionLabel(kind).contains("agents.sessions"))
            #expect(!(AgentSessionsText.detectionHelp(r) ?? "").isEmpty)
            #expect(!(AgentSessionsText.detectionHelp(r) ?? "agents.sessions").contains("agents.sessions"))
        }
    }

    @Test func aGuessedSessionSaysWhyAndHowSure() {
        var r = AgentSessionsWordsTests.receipt()
        r.detection = .inferred
        r.confidence = 0.6
        r.detectionReason = "the last commit has a Co-Authored-By: Claude line."
        #expect(AgentSessionsText.detectionHelp(r)?.contains("Co-Authored-By") == true)
        #expect(AgentSessionsText.confidence(r) == "60% sure")
        r.confidence = 1
        #expect(AgentSessionsText.confidence(r) == nil)
    }

    @Test func gateStatesAreSentences() {
        for status in DocGateStatus.allKnown {
            let g = DocGate(status: status, message: "", docs: [])
            #expect(!AgentSessionsText.gateTitle(g).contains("agents.sessions"))
            #expect(!AgentSessionsText.gateHelp(g).contains("agents.sessions"))
        }
    }

    @Test func counts() {
        #expect(AgentSessionsText.created(2) == "Created 2 documents")
        #expect(AgentSessionsText.findingsOn("a.md", 3) == "a.md (3 open)")
        #expect(AgentSessionsText.onBranch("main") == "on main")
    }

    static func receipt() -> AgentSessionReceipt {
        AgentSessionReceipt(
            sessionID: "s1", repoID: "r1", agent: "claude-code", startedAt: Date(), live: false, filesReadCount: 1,
            filesWrittenCount: 0, filesRead: [], filesWritten: [], docsRead: [], docsWritten: [], docsToUpdate: [], impactChecked: true
        )
    }
}
