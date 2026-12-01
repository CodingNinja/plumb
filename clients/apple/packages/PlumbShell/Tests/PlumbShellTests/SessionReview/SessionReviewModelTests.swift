import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

private extension Trait where Self == ConditionTrait {
    static var demoDaemon: Self {
        .enabled(if: ShellDemoDaemon.isAvailable, Comment(rawValue: ShellDemoDaemon.unavailableReason))
    }
}

@MainActor
@Suite("SessionReview words and states")
struct SessionReviewStateTests {
    @Test func aBackendWithoutSessionReviewSaysSoInsteadOfShowingNothing() async {
        let model = SessionReviewModel(source: .transcript(id: "t1", repoID: "r1"), backend: 0)
        #expect(model.phase == .loading)
        await model.load()
        #expect(model.phase == .unavailable)
    }

    @Test func importingIsAStateOfItsOwn() {
        #expect(SessionReviewModel(source: .file(path: "/x.jsonl", repoID: "r1"), backend: 0).phase == .importing)
    }

    @Test func everyFaultAndStrengthExplainsItself() {
        for f in SessionFault.allKnown {
            #expect(!SessionReviewText.fault(f).contains("sessionreview."))
            #expect(!SessionReviewText.faultHelp(f).contains("sessionreview."))
        }
        for s in PremiseStrength.allKnown {
            #expect(!SessionReviewText.strength(s).contains("sessionreview."))
            #expect(!SessionReviewText.strengthHelp(s).contains("sessionreview."))
        }
    }

    @Test func aFixThatCannotRunSaysWhy() {
        let fix = CorrectionFix(action: .markOutOfDate, text: "x")
        #expect(SessionReviewModel.blocker(fix) != nil)
        #expect(SessionReviewModel.blocker(CorrectionFix(action: .updateDoc, text: "x")) == nil)
    }
}

@MainActor
@Suite("SessionReview demo daemon", .serialized, .timeLimit(.minutes(5)), .demoDaemon)
struct SessionReviewDemoTests {
    private func open() async throws -> (ShellDemoDaemon, SessionReviewModel, String) {
        let daemon = try await ShellDemoDaemon.start(events: .off)
        let backend = daemon.backend
        let tell = try #require(await backend.reposList(ReposListParams()).repos.first { $0.name == "telltale" })
        let list = try await backend.client.api.sessionsTranscripts(SessionsTranscriptsParams(repoID: tell.repoID))
        let t = try #require(list.transcripts.first)
        let model = SessionReviewModel(source: .transcript(id: t.transcriptID, repoID: tell.repoID), backend: backend)
        await model.load()
        return (daemon, model, tell.repoID)
    }

    @Test("load selects the agent's last reply; previous and next move through turns")
    func loadAndStep() async throws {
        let (daemon, model, _) = try await open()
        defer { Task { await daemon.stop() } }
        #expect(model.phase == .ready)
        #expect(!model.turns.isEmpty)
        let last = try #require(model.turns.last { $0.role == "assistant" })
        #expect(model.selected == last.n)
        #expect(model.canExplain)
        let before = model.selected
        model.goPrevious()
        #expect(model.selected != before)
        model.goNext()
        #expect(model.selected == before)
        #expect(!model.readsSoFar.isEmpty)
    }

    @Test("why traces the reply, fix buttons call the judgment ops")
    func whyAndFix() async throws {
        let (daemon, model, _) = try await open()
        defer { Task { await daemon.stop() } }
        await model.explain()
        guard case let .ready(result, _) = model.trace else { Issue.record("trace: \(model.trace)"); return }
        #expect(!result.premises.isEmpty)
        for (i, fix) in result.fixes.enumerated() where SessionReviewModel.writes(fix) && SessionReviewModel.blocker(fix) == nil {
            await model.apply(fix, at: i)
            #expect(model.fixState(i) == .done, Comment(rawValue: "\(fix.action.rawValue): \(model.fixState(i))"))
        }
        model.select(model.turns[0].n)
        guard case .idle = model.trace else { Issue.record("trace should reset"); return }
        #expect(!model.canExplain)
    }

    @Test("a file that is not a session file fails with a sentence")
    func unknownFormat() async throws {
        let daemon = try await ShellDemoDaemon.start(events: .off)
        defer { Task { await daemon.stop() } }
        let tell = try #require(await daemon.backend.reposList(ReposListParams()).repos.first { $0.name == "telltale" })
        let model = SessionReviewModel(source: .file(path: "/tmp/notes.txt", repoID: tell.repoID), backend: daemon.backend)
        await model.load()
        guard case .failed = model.phase else { Issue.record("phase: \(model.phase)"); return }
    }

    @Test("a session file is imported, then reviewed")
    func importsAFile() async throws {
        let daemon = try await ShellDemoDaemon.start(events: .off)
        defer { Task { await daemon.stop() } }
        let tell = try #require(await daemon.backend.reposList(ReposListParams()).repos.first { $0.name == "telltale" })
        let model = SessionReviewModel(source: .file(path: "/tmp/session.jsonl", repoID: tell.repoID), backend: daemon.backend)
        await model.load()
        #expect(model.phase == .ready)
    }
}
