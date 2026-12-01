import os

/// os_signposts for every plumb.v1 request (pf-10): one `request` interval from the frame being written to the
/// result being decoded, with a `response` event when the daemon's answer arrives and a `decode` interval around
/// turning it into Swift values. Instruments' os_signpost instrument (subsystem `app.plumb.client`, category
/// `requests`) then shows, for each page the app opens, how long plumbd took and how long decoding took, and on
/// which thread: decoding runs in the session actor, never on the main thread.
///
/// Signposts cost next to nothing when no trace is recording (`OSSignposter` checks that first).
public enum PlumbSignposts {
    public static let subsystem = "app.plumb.client"
    static let requests = OSSignposter(subsystem: subsystem, category: "requests")

    /// Starts a request's interval; the method name is the message, so the trace shows `request documents.render`.
    static func beginRequest(_ method: String) -> Request {
        let id = requests.makeSignpostID()
        return Request(id: id, state: requests.beginInterval("request", id: id, "\(method, privacy: .public)"))
    }

    /// The daemon's answer arrived (result or error), `bytes` long.
    static func response(_ request: Request, bytes: Int) {
        requests.emitEvent("response", id: request.id, "\(bytes) bytes")
    }

    static func endRequest(_ request: Request, ok: Bool) {
        requests.endInterval("request", request.state, "\(ok ? "ok" : "failed", privacy: .public)")
    }

    /// One request's signpost id and open interval.
    struct Request {
        let id: OSSignpostID
        let state: OSSignpostIntervalState
    }

    /// Times `body`, the decoding of one result, as a `decode` interval.
    static func decode<T>(_ method: String, bytes: Int, _ body: () throws -> T) rethrows -> T {
        try requests.withIntervalSignpost("decode", "\(method, privacy: .public) \(bytes) bytes") {
            try body()
        }
    }
}
