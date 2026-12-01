import Foundation
import PlumbClient
@testable import PlumbRender

/// A session over fixtures-demo with a pass-through builder, a fake clock and an in-memory position store.
@MainActor
struct ReaderHarness {
    let backend: FixtureReaderBackend
    let renderer: PassThroughRenderBuilder
    let positions: MemoryReadingPositionStore
    let clock: FakeReaderClock
    let session: ReaderSession

    init(aiAvailable: Bool = true, context: RenderContext = .standard) throws {
        let backend = try FixtureReaderBackend()
        let renderer = PassThroughRenderBuilder()
        let positions = MemoryReadingPositionStore()
        let clock = FakeReaderClock()
        self.backend = backend
        self.renderer = renderer
        self.positions = positions
        self.clock = clock
        session = ReaderSession(
            backend: backend, renderer: renderer, positions: positions, clock: clock, context: context, aiAvailable: aiAvailable
        )
    }

    /// Opens a reader-set document and waits for pages, overlays and the subscription to settle.
    func open(_ docUID: String, scope: Scope = DemoDocs.scope) async {
        await session.open(scope: scope, docUID: docUID)
        await session.settled()
    }

    /// Waits until the subscription is attached and its first snapshot is consumed.
    func waitForSubscription() async -> Bool {
        await waitUntil("subscription") { await backend.subscriberCount == 1 && session.receivedUpdateCount >= 1 }
    }

    func waitForUpdates(_ count: Int) async -> Bool {
        await waitUntil("updates") { session.receivedUpdateCount >= count }
    }
}
