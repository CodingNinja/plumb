import Foundation
import PlumbClient
@testable import PlumbRender

/// A clock the test moves.
final class FakeReaderClock: ReaderClock, @unchecked Sendable {
    private let lock = NSLock()
    private var current: Date

    init(_ date: Date = Date(timeIntervalSince1970: 1_700_000_000)) {
        current = date
    }

    var now: Date {
        lock.withLock { current }
    }

    func advance(by seconds: TimeInterval) {
        lock.withLock { current = current.addingTimeInterval(seconds) }
    }
}

/// Reading positions kept in memory.
final class MemoryReadingPositionStore: ReadingPositionStore {
    private var values: [String: ReadingPosition] = [:]
    private(set) var saves = 0

    func position(repoID: String, docUID: String) -> ReadingPosition? {
        values["\(repoID)/\(docUID)"]
    }

    func save(_ position: ReadingPosition, repoID: String, docUID: String) {
        saves += 1
        values["\(repoID)/\(docUID)"] = position
    }
}

/// The one hang deadline for waits on slow-but-working things (web view renders, first page). It only catches a hang;
/// a slow machine must not fail a test, and timings are never asserted (lessons 13).
let hangDeadline: Duration = .seconds(120)

/// Polls until `condition` holds (`timeout` at most, 30 s by default), yielding between checks; fails the test otherwise.
@MainActor
func waitUntil(_: String, timeout: Duration = .seconds(30), _ condition: @MainActor () async -> Bool) async -> Bool {
    let deadline = ContinuousClock.now + timeout
    while ContinuousClock.now < deadline {
        if await condition() {
            return true
        }
        try? await Task.sleep(for: .milliseconds(5))
    }
    return false
}

/// The telltale repository's default scope, where every reader document of fixtures-demo lives.
enum DemoDocs {
    static let scope = Scope(repoID: "r_9776797959db", kind: .default)
    static let longDoc = "d_e79b3c6e30ca"
    static let readerElements = "d_ecd22d444b33"
    static let empty = "d_5ba1f5eaf883"
    static let trimReadme = "d_56003e85a6f0"
    static let telemetryPipeline = "d_5135e1ae134b"
    static let vendorEvaluation = "d_66ba5d930136"
    static let overTwoMB = "d_580c49a9dca3"
    static let blobUnavailable = "d_6fac83976725"
    static let trimControl = "d_45cb449585e1"
    static let ratesDoc = "d_f02784215f2b"
    static let ratesFinding = "f_5d14a5d5d01b"
    static let ratesClaim = "c_da6594fb1000"
    static let unverifiedClaim = "c_0464993b9ff7"
    static let lostRepoScope = Scope(repoID: "r_c11923f4a508", kind: .default)
    static let lostRepoDoc = "d_1be8e6694c5b"
}

/// A JSON-RPC error as plumbd sends it (plumb_code, message key, the raw text the UI must never show).
func rpcError(_ code: PlumbCode, key: String, retryable: Bool = false) -> PlumbClientError {
    .rpc(RPCError(
        code: -32000,
        message: "raw daemon text that must never reach the UI",
        data: ErrorData(plumbCode: code, messageKey: key, retryable: retryable)
    ))
}
