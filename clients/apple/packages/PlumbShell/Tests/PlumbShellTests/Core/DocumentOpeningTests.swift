import Foundation
import PlumbRender
@testable import PlumbShell
import Testing

/// The request a shell "Open" hands the host: an optional evidence target, backwards compatible.
@Suite("DocumentOpening.Request")
struct DocumentOpeningRequestTests {
    @Test func aRequestWithEvidenceSurvivesCoding() throws {
        let request = DocumentOpening.Request(
            repoID: "r1", docUID: "d_1", path: "docs/a.md", anchor: "intro", evidence: EvidenceTarget(findingID: "f_1", lineStart: 4, lineEnd: 6)
        )
        let data = try JSONEncoder().encode(request)
        let decoded = try JSONDecoder().decode(DocumentOpening.Request.self, from: data)
        #expect(decoded == request)
        #expect(decoded.evidence?.lineEnd == 6)
    }

    @Test func aRequestSavedBeforeEvidenceStillDecodes() throws {
        let old = Data(#"{"repoID":"r1","docUID":"d_1","path":"docs/a.md","anchor":"intro","intent":"verify"}"#.utf8)
        let decoded = try JSONDecoder().decode(DocumentOpening.Request.self, from: old)
        #expect(decoded == DocumentOpening.Request(repoID: "r1", docUID: "d_1", path: "docs/a.md", anchor: "intro", intent: .verify))
        #expect(decoded.evidence == nil)
    }

    @Test @MainActor func theOpenerPassesTheRequestThroughUnchanged() {
        var seen: [DocumentOpening.Request] = []
        let opening = DocumentOpening { seen.append($0) }
        let request = DocumentOpening.Request(repoID: "r1", docUID: "d_1", path: "a.md", evidence: EvidenceTarget(lineStart: 9))
        opening(request)
        #expect(seen == [request])
    }
}
