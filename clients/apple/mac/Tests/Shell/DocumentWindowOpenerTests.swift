import Foundation
import PlumbRender
import PlumbShell
import Testing
@testable import Plumb

/// Today's Open and Verify reach m6b-27's reader window through `ShellEnvironment.documentOpening`.
@MainActor
@Suite("Document opening")
struct DocumentWindowOpenerTests {
    @Test func routesAskedForBeforeAttachWaitThenOpenInOrder() {
        let opener = DocumentWindowOpener()
        let first = DocumentRoute(repoID: "r1", docUID: "d1")
        let second = DocumentRoute(repoID: "r1", docUID: "d2", intent: .verify)
        opener.open(first)
        opener.open(second)
        #expect(opener.pending == [first, second])

        var opened: [DocumentRoute] = []
        opener.attach { opened.append($0) }
        #expect(opened == [first, second])
        #expect(opener.pending.isEmpty)

        opener.open(first)
        #expect(opened == [first, second, first])
    }

    @Test func theShellEnvironmentOpensTheReaderWindow() throws {
        let model = ShellAppModel(arguments: ["Plumb"], managesConnection: false)
        let opening = try #require(model.environment.documentOpening, "Open and Verify are offered: a reader window exists")
        var opened: [DocumentRoute] = []
        model.documents.attach { opened.append($0) }
        opening(DocumentOpening.Request(repoID: "r1", docUID: "d9", path: "docs/a.md", anchor: "intro", intent: .verify))
        #expect(opened == [DocumentRoute(repoID: "r1", docUID: "d9", path: "docs/a.md", anchor: "intro", intent: .verify)])
    }

    @Test func theShellEnvironmentPassesAFindingsEvidenceOn() throws {
        let model = ShellAppModel(arguments: ["Plumb"], managesConnection: false)
        let opening = try #require(model.environment.documentOpening)
        var opened: [DocumentRoute] = []
        model.documents.attach { opened.append($0) }
        let evidence = EvidenceTarget(findingID: "f_1", lineStart: 14, lineEnd: 15)
        opening(DocumentOpening.Request(repoID: "r1", docUID: "d9", path: "docs/a.md", evidence: evidence))
        #expect(opened.first?.evidence == evidence)
    }

    @Test func aWindowThatAlreadyShowsTheDocumentMarksTheNewEvidence() {
        let app = ReaderAppModel(arguments: ["Plumb"], managesConnection: false)
        let route = DocumentRoute(repoID: "r1", docUID: "d9")
        let window = app.makeWindowModel(route: route, openWindow: { _ in })
        let opener = DocumentWindowOpener()
        var opened: [DocumentRoute] = []
        opener.attach { opened.append($0) }
        let evidence = EvidenceTarget(findingID: "f_2", lineStart: 30)
        opener.open(DocumentRoute(repoID: "r1", docUID: "d9", evidence: evidence))
        #expect(window.requestedEvidence == evidence, "the open window is handed the span")
        #expect(opened.count == 1, "and openWindow still runs: an equal route focuses that window")
        opener.open(DocumentRoute(repoID: "r1", docUID: "other", evidence: EvidenceTarget(lineStart: 1)))
        #expect(window.requestedEvidence == evidence, "another document's finding is not this window's")
    }
}
