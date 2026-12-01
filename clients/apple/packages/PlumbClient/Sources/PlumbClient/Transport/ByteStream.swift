import Foundation
import Network
import Synchronization

/// An ordered, reliable byte stream: what the WebSocket layer runs on. `NWByteStream` is the production one;
/// tests supply their own.
public protocol ByteStream: Sendable {
    /// Writes all of `data`. Calls are written in the order they are made.
    func send(_ data: Data) async throws
    /// Returns at least one byte, or nil once the peer has closed its side.
    func receive(maximumLength: Int) async throws -> Data?
    /// Tears the stream down at once; pending and later calls fail.
    func cancel()
}

/// Why a byte stream could not be opened or used.
public enum ByteStreamError: Error, Equatable, Sendable {
    /// The endpoint refused or could not be reached (for example, no daemon is listening on the socket).
    case unreachable(String)
    /// The connection did not become ready within the timeout.
    case timedOut
    /// The stream failed after it was open.
    case failed(String)
    /// The stream was cancelled locally.
    case cancelled
}

/// A `ByteStream` over a Network.framework `NWConnection`: a Unix domain socket for the local door, TCP or TLS later.
public final class NWByteStream: ByteStream {
    private let connection: NWConnection

    private init(connection: NWConnection) {
        self.connection = connection
    }

    /// Opens a stream to `path`, a Unix domain socket.
    public static func connect(unixPath path: String, timeout: Duration) async throws -> NWByteStream {
        try await connect(to: .unix(path: path), parameters: .tcp, timeout: timeout)
    }

    /// Opens a connection and waits until it is ready. A connection that has to wait for the network (the
    /// endpoint refused it, the socket file is missing) fails at once: the caller owns retrying.
    public static func connect(to endpoint: NWEndpoint, parameters: NWParameters, timeout: Duration) async throws -> NWByteStream {
        let queue = DispatchQueue(label: "plumb.client.stream")
        let connection = NWConnection(to: endpoint, using: parameters)
        let gate = Mutex<CheckedContinuation<Void, any Error>?>(nil)
        let finish: @Sendable (Result<Void, any Error>) -> Void = { result in
            guard let continuation = gate.withLock({ value -> CheckedContinuation<Void, any Error>? in
                defer { value = nil }
                return value
            }) else { return }
            if case .failure = result {
                connection.stateUpdateHandler = nil
                connection.cancel()
            }
            continuation.resume(with: result)
        }
        try await withTaskCancellationHandler {
            try await withCheckedThrowingContinuation { (continuation: CheckedContinuation<Void, any Error>) in
                gate.withLock { $0 = continuation }
                connection.stateUpdateHandler = { state in
                    switch state {
                    case .ready:
                        finish(.success(()))
                    case let .waiting(error), let .failed(error):
                        finish(.failure(ByteStreamError.unreachable(error.localizedDescription)))
                    case .cancelled:
                        finish(.failure(ByteStreamError.cancelled))
                    case .setup, .preparing:
                        break
                    @unknown default:
                        break
                    }
                }
                connection.start(queue: queue)
                queue.asyncAfter(deadline: .now() + timeout.timeInterval) {
                    finish(.failure(ByteStreamError.timedOut))
                }
            }
        } onCancel: {
            finish(.failure(CancellationError()))
        }
        return NWByteStream(connection: connection)
    }

    public func send(_ data: Data) async throws {
        try await withCheckedThrowingContinuation { (continuation: CheckedContinuation<Void, any Error>) in
            connection.send(content: data, completion: .contentProcessed { error in
                if let error {
                    continuation.resume(throwing: ByteStreamError.failed(error.localizedDescription))
                } else {
                    continuation.resume()
                }
            })
        }
    }

    public func receive(maximumLength: Int) async throws -> Data? {
        try await withCheckedThrowingContinuation { (continuation: CheckedContinuation<Data?, any Error>) in
            connection.receive(minimumIncompleteLength: 1, maximumLength: maximumLength) { data, _, isComplete, error in
                if let data, !data.isEmpty {
                    continuation.resume(returning: data)
                } else if let error {
                    continuation.resume(throwing: ByteStreamError.failed(error.localizedDescription))
                } else if isComplete {
                    continuation.resume(returning: nil)
                } else {
                    continuation.resume(throwing: ByteStreamError.failed("empty read"))
                }
            }
        }
    }

    public func cancel() {
        connection.cancel()
    }
}

extension Duration {
    /// The duration in seconds, for Dispatch and Foundation APIs.
    var timeInterval: TimeInterval {
        let parts = components
        return TimeInterval(parts.seconds) + TimeInterval(parts.attoseconds) / 1e18
    }
}
