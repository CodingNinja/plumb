import Foundation
import os
import PlumbClient
import PlumbSnapshotSupport
@testable import PlumbRender

/// A ReaderBackend that replays fixtures-demo: every request is looked up in `responses/reader/index.json` by method
/// and canonical params (`_meta` and `content_oid` ignored), and answers with the recorded result or JSON-RPC
/// error. A test can replace any of documents.get, documents.render and documents.overlays with a closure, and
/// drives the documents.detail subscription by hand (`emit`) or from a recorded script (`play`).
actor FixtureReaderBackend: ReaderBackend {
    struct Call: Equatable, Sendable {
        var method: String
        var docUID: String?
        var cursor: String?
        var contentOid: String?
    }

    enum FixtureError: Error, CustomStringConvertible {
        case noRecording(method: String, params: String)
        var description: String {
            switch self {
            case let .noRecording(method, params): "fixtures-demo has no recorded answer for \(method) \(params)"
            }
        }
    }

    typealias GetHandler = @Sendable (DocumentsGetParams) async throws -> DocumentDetail
    typealias RenderHandler = @Sendable (DocumentsRenderParams) async throws -> RenderPage
    typealias OverlaysHandler = @Sendable (DocumentsOverlaysParams) async throws -> DocumentOverlays

    private struct Entry {
        var outcome: String
        var file: String
    }

    private var index: [String: Entry] = [:]
    private(set) var calls: [Call] = []
    private var getHandler: GetHandler?
    private var renderHandler: RenderHandler?
    private var overlaysHandler: OverlaysHandler?
    private var continuations: [AsyncThrowingStream<PlumbSubscriptionUpdate, any Error>.Continuation] = []
    private(set) var subscriptions: [DocumentDetailTopicParams] = []
    /// Yield `.snapshot(documents.get)` as the first update of every subscription (what plumbd does).
    var autoSnapshot = true
    /// Replacements for any recorded answer (reads and writes): a result, or a thrown error.
    private var handlers: [String: @Sendable (any Sendable) async throws -> any Sendable] = [:]
    /// Every request of a method in order, writes included (so a test sees params and idempotency keys).
    private(set) var requests: [String: [any Sendable]] = [:]
    /// What the write ops answered for an idempotency key (plumbd replays the first answer for a key it has seen).
    private var written: [String: any Sendable] = [:]
    /// How many writes of each method took effect (a replayed key does not count).
    private(set) var applied: [String: Int] = [:]
    private var failures: [String: [any Error]] = [:]
    private var judgments = 0
    /// What `documents.verify` stored per doc: the Lock tab and the next proposal show it.
    private var sealed: [String: (lockfile: Lockfile, validity: ValidityInfo)] = [:]
    /// How long a write's undo window stays open (the session's FakeReaderClock starts at 1_700_000_000).
    var undoUntil = Date(timeIntervalSince1970: 1_700_000_600)

    init() throws {
        // The reader area's recordings, and the shell area's for the ops the reader shares (findings.get, findings.list).
        for area in ["reader", "shell"] {
            let data = try FixturesDemo.data("responses/\(area)/index.json")
            guard let root = try JSONSerialization.jsonObject(with: data) as? [String: Any], let calls = root["calls"] as? [[String: Any]] else {
                throw FixtureError.noRecording(method: "index", params: "responses/\(area)/index.json has an unexpected shape")
            }
            for call in calls {
                guard let method = call["method"] as? String, let params = call["params"], let outcome = call["outcome"] as? String,
                      let file = call["file"] as? String else { continue }
                let key = Self.key(method, Self.canonical(params, method: method))
                if index[key] == nil {
                    index[key] = Entry(outcome: outcome, file: "\(area)/\(file)")
                }
            }
        }
    }

    // MARK: Test control

    func onGet(_ handler: GetHandler?) {
        getHandler = handler
    }

    func onRender(_ handler: RenderHandler?) {
        renderHandler = handler
    }

    func onOverlays(_ handler: OverlaysHandler?) {
        overlaysHandler = handler
    }

    /// Replaces the recorded answer of `method` (for example "documents.verify") with `handler`; nil restores it.
    func on<P: Sendable, R: Sendable>(_ method: String, _: P.Type, _ handler: (@Sendable (P) async throws -> R)?) {
        guard let handler else {
            handlers[method] = nil
            return
        }
        handlers[method] = { params in
            guard let typed = params as? P else { throw FixtureError.noRecording(method: method, params: "unexpected params type") }
            return try await handler(typed)
        }
    }

    /// Makes the next `times` requests of `method` throw `error` (a dropped connection, a refusal). A failed write
    /// takes no effect and stores no answer for its key.
    func failNext(_ method: String, _ error: any Error, times: Int = 1) {
        failures[method, default: []].append(contentsOf: Array(repeating: error, count: times))
    }

    /// The requests of `method`, typed.
    func requests<P: Sendable>(_ method: String, as _: P.Type) -> [P] {
        (requests[method] ?? []).compactMap { $0 as? P }
    }

    func setAutoSnapshot(_ value: Bool) {
        autoSnapshot = value
    }

    func callCount(_ method: String) -> Int {
        calls.filter { $0.method == method }.count
    }

    var subscriberCount: Int { continuations.count }

    func emit(_ update: PlumbSubscriptionUpdate) {
        for continuation in continuations {
            continuation.yield(update)
        }
    }

    func endSubscriptions(throwing error: (any Error)? = nil) {
        for continuation in continuations {
            continuation.finish(throwing: error)
        }
        continuations = []
    }

    /// Replays a recorded `events/reader/documents.detail/<name>.jsonl`: the first line is the subscribe result, the
    /// others are `sub.event` params. Returns the updates so a test can feed them one by one.
    static func script(_ name: String) throws -> [PlumbSubscriptionUpdate] {
        let text = try String(decoding: FixturesDemo.data("events/reader/documents.detail/\(name).jsonl"), as: UTF8.self)
        let decoder = PlumbCoding.makeDecoder()
        var updates: [PlumbSubscriptionUpdate] = []
        for (number, line) in text.split(separator: "\n").enumerated() {
            let data = Data(line.utf8)
            try updates.append(number == 0 ? .snapshot(decoder.decode(SubscribeResult.self, from: data)) : .event(decoder.decode(
                SubEventParams.self,
                from: data
            )))
        }
        return updates
    }

    // MARK: ReaderBackend

    func documentsGet(_ params: DocumentsGetParams) async throws -> DocumentDetail {
        record("documents.get", params.docUID, nil, nil)
        if let getHandler {
            return try await getHandler(params)
        }
        return try replay("documents.get", params, DocumentDetail.self)
    }

    func documentsRender(_ params: DocumentsRenderParams) async throws -> RenderPage {
        record("documents.render", params.docUID, params.cursor, params.contentOid)
        if let renderHandler {
            return try await renderHandler(params)
        }
        return try replay("documents.render", params, RenderPage.self)
    }

    func documentsSource(_ params: DocumentsSourceParams) async throws -> SourcePage {
        record("documents.source", params.docUID, params.cursor, nil)
        return try await answer("documents.source", params, SourcePage.self)
    }

    func documentsOverlays(_ params: DocumentsOverlaysParams) async throws -> DocumentOverlays {
        record("documents.overlays", params.docUID, params.cursor, nil)
        if let overlaysHandler {
            return try await overlaysHandler(params)
        }
        return try replay("documents.overlays", params, DocumentOverlays.self)
    }

    func documentsSectionDiff(_ params: DocumentsSectionDiffParams) async throws -> SectionDiff {
        record("documents.sectionDiff", params.docUID, params.cursor, nil)
        return try await answer("documents.sectionDiff", params, SectionDiff.self)
    }

    func documentsConnections(_ params: DocumentsConnectionsParams) async throws -> ConnectionsResult {
        record("documents.connections", params.docUID, params.cursor, nil)
        return try await answer("documents.connections", params, ConnectionsResult.self)
    }

    func documentsHistory(_ params: DocumentsHistoryParams) async throws -> HistoryResult {
        record("documents.history", params.docUID, params.cursor, nil)
        return try await answer("documents.history", params, HistoryResult.self)
    }

    func documentsVerification(_ params: DocumentsVerificationParams) async throws -> VerificationInfo {
        record("documents.verification", params.docUID, nil, nil)
        if handlers["documents.verification"] == nil, let sealed = sealed[params.docUID] {
            // After a Verify the daemon proposes against the lock it just stored.
            var info = try replay("documents.verification", params, VerificationInfo.self)
            info.lockfile = sealed.lockfile
            info.validity = sealed.validity
            return info
        }
        return try await answer("documents.verification", params, VerificationInfo.self)
    }

    func documentsImplementation(_ params: DocumentsImplementationParams) async throws -> ImplementationResult {
        record("documents.implementation", params.docUID, params.cursor, nil)
        return try await answer("documents.implementation", params, ImplementationResult.self)
    }

    func claimsGet(_ params: ClaimsGetParams) async throws -> ClaimDetail {
        record("claims.get", nil, nil, nil)
        return try await answer("claims.get", params, ClaimDetail.self)
    }

    func codePeek(_ params: CodePeekParams) async throws -> CodePeek {
        record("code.peek", params.docUID, nil, nil)
        return try await answer("code.peek", params, CodePeek.self)
    }

    func findingsList(_ params: FindingsListParams) async throws -> FindingsListResult {
        record("findings.list", params.docUID, params.cursor, nil)
        return try await answer("findings.list", params, FindingsListResult.self)
    }

    func findingsGet(_ params: FindingsGetParams) async throws -> FindingDetail {
        record("findings.get", nil, nil, nil)
        return try await answer("findings.get", params, FindingDetail.self)
    }

    // MARK: Writes

    func documentsVerify(_ params: DocumentsVerifyParams) async throws -> VerifyResult {
        record("documents.verify", params.docUID, nil, nil)
        return try await write("documents.verify", params, params.meta, VerifyResult.self) {
            try verifyAnswer(params)
        }
    }

    func refutationsRecord(_ params: RefutationsRecordParams) async throws -> JudgmentResult {
        record("refutations.record", nil, nil, nil)
        return try await write("refutations.record", params, params.meta, JudgmentResult.self) {
            let target = params.claimID ?? "ref_\(params.subject)"
            return JudgmentResult(
                judgmentID: nextJudgmentID(), applied: [AppliedJudgment(targetKind: .refutation, targetID: target, effect: "refuted")], undoUntil: undoUntil
            )
        }
    }

    func findingsSetState(_ params: FindingsSetStateParams) async throws -> JudgmentResult {
        record("findings.setState", nil, nil, nil)
        return try await write("findings.setState", params, params.meta, JudgmentResult.self) {
            JudgmentResult(
                judgmentID: nextJudgmentID(),
                applied: params.findingIds.map {
                    AppliedJudgment(targetKind: .finding, targetID: $0, state: FindingState(rawValue: params.state.rawValue), effect: "judged")
                },
                undoUntil: undoUntil
            )
        }
    }

    func judgmentsUndo(_ params: JudgmentsUndoParams) async throws -> JudgmentResult {
        record("judgments.undo", nil, nil, nil)
        return try await write("judgments.undo", params, params.meta, JudgmentResult.self) {
            JudgmentResult(judgmentID: params.judgmentID, applied: [])
        }
    }

    func subscribeDocumentsDetail(_ params: DocumentDetailTopicParams, cursor _: String?) async -> PlumbSubscription {
        subscriptions.append(params)
        let (stream, continuation) = PlumbSubscription.makeStream()
        continuations.append(continuation)
        if autoSnapshot, let detail = try? replay("documents.get", DocumentsGetParams(scope: params.scope, docUID: params.docUID), DocumentDetail.self) {
            continuation.yield(.snapshot(SubscribeResult(sub: "sub-1", cursor: "0", snapshot: .documentsDetail(detail))))
        }
        return stream
    }

    // MARK: Replay

    private func record(_ method: String, _ docUID: String?, _ cursor: String?, _ contentOid: String?) {
        calls.append(Call(method: method, docUID: docUID, cursor: cursor, contentOid: contentOid))
    }

    private func answer<P: Encodable & Sendable, R: Decodable & Sendable>(_ method: String, _ params: P, _: R.Type) async throws -> R {
        requests[method, default: []].append(params)
        try failIfAsked(method)
        if let handler = handlers[method] {
            guard let value = try await handler(params) as? R else {
                throw FixtureError.noRecording(method: method, params: "handler answered another type")
            }
            return value
        }
        return try replay(method, params, R.self)
    }

    /// A write: the handler (or the default answer) runs once per idempotency key; the same key later returns the
    /// first answer without taking effect again.
    private func write<P: Sendable, R: Sendable>(
        _ method: String, _ params: P, _ meta: WriteMeta, _: R.Type, _ fallback: () async throws -> R
    ) async throws -> R {
        requests[method, default: []].append(params)
        try failIfAsked(method)
        let key = "\(method)|\(meta.idempotencyKey)"
        if let earlier = written[key] as? R {
            return earlier
        }
        let value: R
        if let handler = handlers[method] {
            guard let typed = try await handler(params) as? R else {
                throw FixtureError.noRecording(method: method, params: "handler answered another type")
            }
            value = typed
        } else {
            value = try await fallback()
        }
        written[key] = value
        applied[method, default: 0] += 1
        return value
    }

    private func failIfAsked(_ method: String) throws {
        if var queue = failures[method], !queue.isEmpty {
            let error = queue.removeFirst()
            failures[method] = queue
            throw error
        }
    }

    private func nextJudgmentID() -> String {
        judgments += 1
        return "j_fixture_\(judgments)"
    }

    /// What plumbd answers to a Verify of the proposal the fixtures recorded: the chosen dependencies locked at the
    /// commit, `verified_current`, the seal "by you".
    private func verifyAnswer(_ params: DocumentsVerifyParams) throws -> VerifyResult {
        let proposal = try replay(
            "documents.verification", DocumentsVerificationParams(scope: Scope(repoID: params.meta.repoID ?? "", kind: .default), docUID: params.docUID),
            VerificationInfo.self
        ).proposal
        let chosen = params.dependencyIds.compactMap { id in proposal.dependencies.first { $0.dependencyID == id } }
        let entries = chosen.map {
            LockEntry(
                dependencyID: $0.dependencyID, kind: $0.kind, label: $0.label, path: $0.path, symbol: $0.symbol, literal: $0.literal,
                hash: $0.hash, signatureHash: $0.signatureHash, bodyHash: $0.bodyHash, tier: $0.tier, diverged: false, currentHash: $0.hash
            )
        }
        let me = ActorInfo(kind: .human, name: "you", isYou: true)
        let at = Date(timeIntervalSince1970: 1_700_000_100)
        let lockfile = Lockfile(commit: params.commit, verifiedAt: at, by: me, note: params.note, entries: entries)
        let validity = ValidityInfo(
            state: .verifiedCurrent, basis: .observed, verified: VerificationStamp(commit: params.commit, verifiedAt: at, by: me), diverged: 0
        )
        sealed[params.docUID] = (lockfile, validity)
        return VerifyResult(
            judgmentID: nextJudgmentID(),
            applied: [AppliedJudgment(targetKind: .verification, targetID: params.docUID, effect: "verified_current")],
            undoUntil: undoUntil, lockfile: lockfile, validity: validity
        )
    }

    private func replay<P: Encodable, R: Decodable>(_ method: String, _ params: P, _: R.Type) throws -> R {
        let object = try JSONSerialization.jsonObject(with: PlumbCoding.makeEncoder().encode(params))
        let canonical = Self.canonical(object, method: method)
        guard let entry = index[Self.key(method, canonical)] else { throw FixtureError.noRecording(method: method, params: canonical) }
        let data = try FixturesDemo.data("responses/\(entry.file)")
        let decoder = PlumbCoding.makeDecoder()
        if entry.outcome == "result" {
            return try decoder.decode(R.self, from: data)
        }
        throw try PlumbClientError.rpc(decoder.decode(RPCError.self, from: data))
    }

    private static func key(_ method: String, _ canonical: String) -> String {
        "\(method) \(canonical)"
    }

    /// Sorted-key JSON of the params without `_meta` and `content_oid`.
    private static func canonical(_ params: Any, method: String) -> String {
        var object = params
        if var dictionary = object as? [String: Any] {
            dictionary.removeValue(forKey: "_meta")
            dictionary.removeValue(forKey: "content_oid")
            if method == "code.peek" {
                // The recordings were made without the doc uid (it only selects the changed-since-verified baseline).
                dictionary.removeValue(forKey: "doc_uid")
            }
            object = dictionary
        }
        guard let data = try? JSONSerialization.data(withJSONObject: object, options: [.sortedKeys, .withoutEscapingSlashes]) else { return "?" }
        return String(decoding: data, as: UTF8.self)
    }
}

/// A flag a handler sets from another task (for example "my request was cancelled").
final class Flag: Sendable {
    private let value = OSAllocatedUnfairLock(initialState: false)
    var isSet: Bool { value.withLock { $0 } }
    func set() {
        value.withLock { $0 = true }
    }
}
