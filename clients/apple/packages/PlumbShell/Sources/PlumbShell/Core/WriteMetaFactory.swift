import Foundation
import PlumbClient

/// Makes `_meta` for requests (AM1 §5.4, S50).
///
/// - `newWrite(repoID:)`: once per *intent* (one key press, one menu choice, one undo). The fresh
///   `idempotency_key` it carries makes a retry of that same intent safe: retry with the same params, never with a
///   new key. A second, separate intent always gets a new key, even when its params are identical.
/// - `stamped(_:)`: once per *request*: a fresh `trace_id`, so a retry is a new request of the same intent.
/// - `read(repoID:)`: `_meta` for a read, with a fresh `trace_id`.
public struct WriteMetaFactory: Sendable {
    private let makeID: @Sendable () -> String

    /// `makeID` must return a new unique string on every call; tests inject a counter.
    public init(makeID: @escaping @Sendable () -> String = { UUID().uuidString.lowercased() }) {
        self.makeID = makeID
    }

    /// `_meta` for one new write intent: a fresh idempotency key, no trace id yet.
    public func newWrite(repoID: String? = nil) -> WriteMeta {
        WriteMeta(repoID: repoID, idempotencyKey: "ik-\(makeID())")
    }

    /// The same write intent with a fresh trace id for this request; the idempotency key is kept.
    public func stamped(_ meta: WriteMeta) -> WriteMeta {
        var meta = meta
        meta.traceID = traceID()
        return meta
    }

    /// `_meta` for a read: the caller's meta (or none) with a fresh trace id when it has none.
    public func read(_ meta: RequestMeta? = nil, repoID: String? = nil) -> RequestMeta {
        var meta = meta ?? RequestMeta(repoID: repoID)
        if meta.traceID == nil {
            meta.traceID = traceID()
        }
        return meta
    }

    /// A new trace id (logged with PlumbLog by the backend).
    public func traceID() -> String {
        "tr-\(makeID())"
    }
}
