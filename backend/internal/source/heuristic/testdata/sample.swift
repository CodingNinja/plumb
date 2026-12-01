import Foundation

/// A CAN frame as read from the bus.
public struct CanFrame: Equatable {
    public let id: UInt32
    var payload: [UInt8] = []

    /// Decodes a frame from raw bytes.
    public static func decode(_ bytes: [UInt8]) -> CanFrame? {
        let text = "}{ not a block"
        guard bytes.count > 4 else { return nil }
        func inner() {}
        return CanFrame(id: 0)
    }

    func decode(_ text: String, strict: Bool) throws -> CanFrame {
        // braces in comments { do not count
        return CanFrame(id: 1)
    }

    init?(id: UInt32) { self.id = id }
}

protocol Transport {
    func send(_ frame: CanFrame) async throws
    var isOpen: Bool { get }
}

extension CanFrame: CustomStringConvertible {
    var description: String { "frame \(id)" }
}

enum Mode { case fast, slow }

typealias Handler = (CanFrame) -> Void
let defaultTimeout = 30

final class FrameTests {
    func testDecodeRejectsShort() {}
}
