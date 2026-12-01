import CoreGraphics
import CryptoKit
import Foundation
import Network
import PlumbSnapshotSupport

enum DiagramFixtures {
    /// The demo world's Mermaid diagram (fixtures-demo READER_ELEMENTS.md): a flowchart with four labelled nodes.
    static func demoDiagram(filePath: StaticString = #filePath) throws -> String {
        let markdown = try String(decoding: FixturesDemo.data("world/docs/telltale/demo/READER_ELEMENTS.md", filePath: filePath), as: UTF8.self)
        guard let open = markdown.range(of: "```mermaid\n"), let close = markdown.range(of: "\n```", range: open.upperBound ..< markdown.endIndex) else {
            throw DiagramFixtureError.noDiagram
        }
        return String(markdown[open.upperBound ..< close.lowerBound])
    }

    static let demoLabels = ["Helm display", "Trim controller", "CAN gateway", "CAN bus"]

    static func temporaryDirectory() -> URL {
        FileManager.default.temporaryDirectory.appendingPathComponent("plumb-diagrams-\(UUID().uuidString)", isDirectory: true)
    }

    /// A one-page vector PDF drawn with Core Graphics (a box and a bar), for view snapshots that must not depend on WebKit.
    static func vectorPDF(size: CGSize) -> Data {
        let data = NSMutableData()
        var box = CGRect(origin: .zero, size: size)
        guard let consumer = CGDataConsumer(data: data), let context = CGContext(consumer: consumer, mediaBox: &box, nil) else {
            preconditionFailure("a PDF context over memory always opens")
        }
        context.beginPDFPage(nil)
        context.setFillColor(CGColor(gray: 1, alpha: 1))
        context.setStrokeColor(CGColor(gray: 0.45, alpha: 1))
        context.setLineWidth(1)
        let node = box.insetBy(dx: 12, dy: 12)
        context.addPath(CGPath(roundedRect: node, cornerWidth: 8, cornerHeight: 8, transform: nil))
        context.drawPath(using: .fillStroke)
        context.setFillColor(CGColor(gray: 0.1, alpha: 1))
        context.fill(CGRect(x: node.minX + 16, y: node.midY - 2, width: node.width - 32, height: 4))
        context.endPDFPage()
        context.closePDF()
        return data as Data
    }

    static func sha256Hex(_ data: Data) -> String {
        SHA256.hash(data: data).map { String(format: "%02x", $0) }.joined()
    }
}

enum DiagramFixtureError: Error {
    case noDiagram
}

/// A loopback TCP listener that counts connections: the test double for "the page made a network request".
final class HitCounter: @unchecked Sendable {
    private let listener: NWListener
    private let lock = NSLock()
    private var count = 0
    private(set) var port: UInt16 = 0

    init() throws {
        listener = try NWListener(using: .tcp, on: .any)
        let ready = DispatchSemaphore(value: 0)
        listener.newConnectionHandler = { [weak self] connection in
            self?.lock.withLock { self?.count += 1 }
            connection.cancel()
        }
        listener.stateUpdateHandler = { [weak self] state in
            if case .ready = state, let self {
                port = listener.port?.rawValue ?? 0
                ready.signal()
            }
        }
        listener.start(queue: .global())
        guard ready.wait(timeout: .now() + 30) == .success, port != 0 else { throw DiagramFixtureError.noDiagram }
    }

    var hits: Int { lock.withLock { count } }

    deinit { listener.cancel() }
}
