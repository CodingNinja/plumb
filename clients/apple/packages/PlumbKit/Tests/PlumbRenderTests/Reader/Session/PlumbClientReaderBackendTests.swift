import Foundation
import os
import PlumbClient
@testable import PlumbRender
import Testing

/// What PlumbClientReaderBackend sends: a transport that records each request's method and encoded params.
private final class RecordingTransport: PlumbTransport {
    private let sent = OSAllocatedUnfairLock(initialState: [(method: String, json: Data)]())
    /// The requests in order, params parsed from what went on the wire.
    var requests: [(method: String, params: [String: Any])] {
        sent.withLock { $0 }.map { ($0.method, (try? JSONSerialization.jsonObject(with: $0.json) as? [String: Any]) ?? [:]) }
    }

    /// Answers for `documents.get`; every other call throws.
    let answer: DocumentDetail

    init(answer: DocumentDetail) {
        self.answer = answer
    }

    func request<Params: Encodable & Sendable, Result: Decodable & Sendable>(method: String, params: Params, as _: Result.Type) async throws -> Result {
        let json = try PlumbCoding.makeEncoder().encode(params)
        sent.withLock { $0.append((method, json)) }
        guard let result = answer as? Result else {
            throw PlumbClientError.rpc(RPCError(
                code: -32000,
                message: "no answer",
                data: ErrorData(plumbCode: .unavailable, messageKey: "error.unavailable", retryable: true)
            ))
        }
        return result
    }

    func notify<Params: Encodable & Sendable>(method _: String, params _: Params) async throws {}
}

@Suite("PlumbClientReaderBackend")
struct PlumbClientReaderBackendTests {
    private func make() throws -> (PlumbClientReaderBackend, RecordingTransport, OSAllocatedUnfairLock<Int>) {
        let detail = try CoreFixtures.decode(DocumentDetail.self, "responses/reader/documents.get/docs-telemetry-pipeline-md.json")
        let transport = RecordingTransport(answer: detail)
        let counter = OSAllocatedUnfairLock(initialState: 0)
        let backend = PlumbClientReaderBackend(
            api: PlumbV1Client(transport: transport),
            subscribe: { _, _ in PlumbSubscription { $0.finish() } },
            traceID: { counter.withLock { value in
                value += 1
                return "trace-\(value)"
            } }
        )
        return (backend, transport, counter)
    }

    @Test func everyReadCarriesATraceId() async throws {
        let (backend, transport, _) = try make()
        _ = try await backend.documentsGet(DocumentsGetParams(scope: DemoDocs.scope, docUID: DemoDocs.telemetryPipeline))
        #expect(transport.requests.map(\.method) == [PlumbMethod.documentsGet])
        let meta = try #require(transport.requests.first?.params["_meta"] as? [String: Any])
        #expect(meta["trace_id"] as? String == "trace-1")
        #expect(transport.requests.first?.params["doc_uid"] as? String == DemoDocs.telemetryPipeline)
    }

    @Test func aCallersOwnTraceIdAndOtherMetaAreKept() async throws {
        let (backend, transport, counter) = try make()
        let params = DocumentsGetParams(scope: DemoDocs.scope, docUID: DemoDocs.telemetryPipeline, meta: RequestMeta(deadlineMS: 500, traceID: "mine"))
        _ = try await backend.documentsGet(params)
        let meta = try #require(transport.requests.first?.params["_meta"] as? [String: Any])
        #expect(meta["trace_id"] as? String == "mine")
        #expect(meta["deadline_ms"] as? Int == 500)
        #expect(counter.withLock { $0 } == 0)
    }

    @Test func aWriteKeepsItsIdempotencyKeyAndGainsATraceId() async throws {
        let (backend, transport, _) = try make()
        let params = JudgmentsUndoParams(judgmentID: "j_1", meta: WriteMeta(idempotencyKey: "key-1"))
        await #expect(throws: PlumbClientError.self) { _ = try await backend.judgmentsUndo(params) }
        let meta = try #require(transport.requests.first?.params["_meta"] as? [String: Any])
        #expect(meta["idempotency_key"] as? String == "key-1")
        #expect(meta["trace_id"] as? String == "trace-1")
    }

    @Test func eachRequestGetsItsOwnTraceId() async throws {
        let (backend, transport, _) = try make()
        for _ in 0 ..< 3 {
            _ = try await backend.documentsGet(DocumentsGetParams(scope: DemoDocs.scope, docUID: DemoDocs.telemetryPipeline))
        }
        let ids = transport.requests.compactMap { ($0.params["_meta"] as? [String: Any])?["trace_id"] as? String }
        #expect(ids == ["trace-1", "trace-2", "trace-3"])
    }

    @Test func daemonErrorsPassThroughForTheSessionToMap() async throws {
        let (backend, _, _) = try make()
        do {
            _ = try await backend.documentsRender(DocumentsRenderParams(scope: DemoDocs.scope, docUID: DemoDocs.telemetryPipeline))
            Issue.record("expected an error")
        } catch {
            let mapped = ReaderError(error)
            #expect(mapped.kind == .unavailable)
            #expect(mapped.retryable)
        }
    }

    @Test func overlaysAreFollowedPageByPageWithTheCursor() async throws {
        let backend = try FixtureReaderBackend()
        let base = try CoreFixtures.decode(DocumentOverlays.self, "responses/reader/documents.overlays/src-trim-readme-md.json")
        let cursors = OSAllocatedUnfairLock(initialState: [String?]())
        await backend.onOverlays { params in
            cursors.withLock { $0.append(params.cursor) }
            var page = base
            switch params.cursor {
            case nil:
                page.overlays = Array(base.overlays[0 ..< 20])
                page.nextCursor = "20"
            case "20":
                page.overlays = Array(base.overlays[20 ..< 40])
                page.nextCursor = "40"
            default:
                page.overlays = Array(base.overlays[40...])
                page.nextCursor = nil
            }
            return page
        }
        let all = try await backend.allOverlays(scope: DemoDocs.scope, docUID: DemoDocs.trimReadme)
        #expect(all.overlays == base.overlays)
        #expect(all.nextCursor == nil)
        #expect(cursors.withLock { $0 } == [nil, "20", "40"])
    }

    @Test func aPageOfAnotherContentVersionIsStale() async throws {
        let backend = try FixtureReaderBackend()
        let base = try CoreFixtures.decode(DocumentOverlays.self, "responses/reader/documents.overlays/src-trim-readme-md.json")
        await backend.onOverlays { params in
            var page = base
            if params.cursor != nil {
                page.contentOid = "changed"
            } else {
                page.nextCursor = "1"
            }
            return page
        }
        await #expect(throws: ReaderError.self) { _ = try await backend.allOverlays(scope: DemoDocs.scope, docUID: DemoDocs.trimReadme) }
    }
}
