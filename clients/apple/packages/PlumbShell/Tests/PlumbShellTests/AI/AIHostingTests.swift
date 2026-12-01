import Foundation
import PlumbClient
import Testing
@testable import PlumbShell

/// m89-15: the window's AI store, the palette's "How does ___ work?" reading and the Today change subject.
struct AIHostingTests {
    @MainActor @Test func storeMakesOneModelPerTaskAndSubject() {
        let store = AIReadingStore(source: NoSource())
        let a = store.summary(repoID: "r", docUID: "d1")
        #expect(a != nil)
        #expect(store.summary(repoID: "r", docUID: "d1") === a)
        #expect(store.summary(repoID: "r2", docUID: "d1") !== a)
        #expect(store.change(repoID: "r", docUID: "d1", commit: "abc") !== a)
        #expect(store.briefing(repoID: "r") === store.briefing(repoID: "r"))
        #expect(store.count == 4)
    }

    @MainActor @Test func storeKeepsAtMostItsCapacity() {
        let store = AIReadingStore(source: NoSource())
        let first = store.summary(repoID: "r", docUID: "d0")
        for i in 1...AIReadingStore.capacity { _ = store.summary(repoID: "r", docUID: "d\(i)") }
        #expect(store.count == AIReadingStore.capacity)
        #expect(store.summary(repoID: "r", docUID: "d0") !== first)
    }

    @MainActor @Test func aiOffMeansNoModels() async {
        let store = AIReadingStore(source: NoSource(), readEnabled: { false })
        store.refreshEnabled()
        let deadline = ContinuousClock.now + .seconds(20)
        while store.enabled == nil, ContinuousClock.now < deadline { await Task.yield() }
        #expect(store.enabled == false)
        #expect(store.summary(repoID: "r", docUID: "d1") == nil)
        #expect(store.briefing(repoID: "r") == nil)
    }

    @Test func paletteReadsHowDoesQuestions() {
        #expect(PaletteModel.explainSubject(in: "how does billing work?") == "billing")
        #expect(PaletteModel.explainSubject(in: "How do the release scripts work") == "release scripts")
        #expect(PaletteModel.explainSubject(in: "  how is docs/api working ") == "docs/api")
        #expect(PaletteModel.explainSubject(in: "how does billing") == nil)
        #expect(PaletteModel.explainSubject(in: "billing work") == nil)
        #expect(PaletteModel.explainSubject(in: "why sqlite") == nil)
    }

    @Test func changeSubjectNeedsAChangedDocumentAndCommit() {
        let commitRef = EvidenceRef(kind: EvidenceKind(rawValue: "commit"), label: "c", basis: .observed, commit: "abc123")
        let line = EvidenceLine(basis: .observed, text: "Changed", evidence: [commitRef])
        let doc = DocRef(docUID: "d1", path: "docs/a.md")
        let change = item(kind: .significantChange, subject: doc, evidence: [line])
        #expect(TodayChangeSubject.of(change) == TodayChangeSubject(repoID: "r", docUID: "d1", commit: "abc123"))
        #expect(TodayChangeSubject.of(item(kind: .finding, subject: doc, evidence: [line])) == nil)
        #expect(TodayChangeSubject.of(item(kind: .newDocument, subject: doc, evidence: [])) == nil)
        #expect(TodayChangeSubject.of(item(kind: .significantChange, subject: nil, evidence: [line])) == nil)
    }

    private func item(kind: TodayItemKind, subject: DocRef?, evidence: [EvidenceLine]) -> TodayItem {
        TodayItem(
            itemID: "i", kind: kind, repoID: "r", repoName: "R", title: "T", subject: subject, evidence: evidence,
            createdAt: Date(timeIntervalSince1970: 0), unread: false, quickActions: [], aiPending: false, peeks: []
        )
    }
}

private struct NoSource: AIReadingSource {
    func aiResultsGet(_: AiResultsGetParams) async throws -> AIResultsGetResult { throw CancellationError() }
    func aiRequest(_: AiRequestParams) async throws -> AIRequestResult { throw CancellationError() }
}
