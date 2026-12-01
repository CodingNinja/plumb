import Foundation
@testable import PlumbClient
import Testing

/// The demo daemon through the real PlumbClient transport: the session says it is a demo, and the basic ops work.
@Suite("Demo host", .serialized, .timeLimit(.minutes(5)), DemoDaemon.enabled)
struct DemoHostTests {
    @Test("hello shows feature demo and a +demo build")
    func helloShowsDemo() async throws {
        let daemon = try DemoDaemon()
        let (_, welcome) = try await daemon.start()
        #expect(welcome.features.contains("demo"))
        #expect(welcome.server.build.hasSuffix("+demo"))
        #expect(welcome.server.protocol.hasPrefix("plumb.v1."))
        #expect(welcome.ops.contains(PlumbMethod.systemPing))
        await daemon.stop()
    }

    @Test("system.ping works")
    func ping() async throws {
        let daemon = try DemoDaemon()
        let (client, _) = try await daemon.start()
        let pong = try await client.api.systemPing(SystemPingParams(nonce: "demo-1"))
        #expect(pong.nonce == "demo-1")
        await daemon.stop()
    }
}
