import Foundation
import PlumbClient
@testable import PlumbRender
import Testing

@Suite("ReaderError")
struct ReaderErrorTests {
    private func rpc(_ code: PlumbCode, key: String, retryable: Bool = false, details: [String: String]? = nil) -> RPCError {
        RPCError(
            code: -32000,
            message: "raw daemon text that must never reach the UI",
            data: ErrorData(plumbCode: code, messageKey: key, retryable: retryable, details: details)
        )
    }

    @Test func mapsEveryPlumbCodeToItsKind() {
        let cases: [(PlumbCode, ReaderError.Kind)] = [
            (.notFound, .notFound), (.forbidden, .forbidden), (.conflict, .conflict), (.staleSnapshot, .staleSnapshot),
            (.blobUnavailable, .blobUnavailable), (.repoMissing, .repoMissing), (.invalidParams, .invalidParams),
            (.rateLimited, .rateLimited), (.deadlineExceeded, .deadlineExceeded), (.unavailable, .unavailable),
            (PlumbCode(rawValue: "from_the_future"), .unknown),
        ]
        for (code, kind) in cases {
            #expect(ReaderError(PlumbClientError.rpc(rpc(code, key: "error.\(code.rawValue)"))).kind == kind, "\(code.rawValue)")
        }
    }

    @Test func theSentenceComesFromTheCatalogNeverFromTheDaemonText() {
        let error = ReaderError(PlumbClientError.rpc(rpc(.notFound, key: "error.not_found.doc", details: ["doc_id": "d_1"])))
        #expect(error.message == "This document isn't in the index.")
        #expect(!error.message.contains("raw daemon text"))
        #expect(error.details == ["doc_id": "d_1"])
    }

    @Test func anUnknownMessageKeyFallsBackToTheKindSentence() {
        let error = ReaderError(PlumbClientError.rpc(rpc(.forbidden, key: "error.forbidden.something_new")))
        #expect(error.message == "You don't have access to this document.")
        let unknown = ReaderError(PlumbClientError.rpc(rpc(PlumbCode(rawValue: "x"), key: "error.x")))
        #expect(unknown.message == "Something went wrong reading this document.")
    }

    @Test func everyKindHasASentenceInTheCatalog() {
        for kind in ReaderError.Kind.allCases {
            let message = ReaderError(kind: kind).message
            #expect(message != kind.fallbackKey, "\(kind) has no sentence")
            #expect(!message.isEmpty)
        }
    }

    @Test func retryableComesFromTheDaemon() {
        #expect(ReaderError(PlumbClientError.rpc(rpc(.unavailable, key: "error.unavailable", retryable: true))).retryable)
        #expect(!ReaderError(PlumbClientError.rpc(rpc(.notFound, key: "error.not_found"))).retryable)
    }

    @Test func clientFailuresMapToTheirOwnKinds() {
        let close = WebSocketCloseInfo(code: 1006, reason: "gone", byPeer: true)
        #expect(ReaderError(PlumbClientError.connectionLost(close)).kind == .connectionLost)
        #expect(ReaderError(PlumbClientError.connectionLost(close)).retryable)
        #expect(ReaderError(PlumbClientError.stopped(.requested)).kind == .stopped)
        #expect(ReaderError(PlumbClientError.protocolViolation("bad frame")).kind == .protocolViolation)
        #expect(ReaderError(PlumbClientError.requestTooLarge(bytes: 9)).kind == .protocolViolation)
        #expect(ReaderError(CancellationError()).kind == .cancelled)
        #expect(ReaderError(RenderDocumentError.complete).kind == .render)
        struct Odd: Error {}
        #expect(ReaderError(Odd()).kind == .unknown)
        let own = ReaderError(kind: .render)
        #expect(ReaderError(own) == own)
    }

    @Test func aRpcErrorWithoutDataIsUnknown() {
        #expect(ReaderError(RPCError(code: -32601, message: "method not found")).kind == .unknown)
    }

    @Test func readerProblemsFillTheirPlaceholders() {
        let withCommit = ReaderError(
            problem: ReadProblem(kind: .unreadable, shownFromCommit: "2d5dd6d94f3cc3a8e58b5353ac515a776c9b74c0", messageKey: "reader.problem.unreadable"),
            path: "TRIM_CONTROL.md"
        )
        #expect(withCommit.message == "Plumb couldn't read TRIM_CONTROL.md. Showing the last version it saved (2d5dd6d).")
        let withoutCommit = ReaderError(problem: ReadProblem(kind: .encoding, shownFromCommit: nil, messageKey: "reader.problem.encoding"), path: "x.md")
        #expect(withoutCommit.message == "x.md isn't plain text Plumb can read.")
    }
}
