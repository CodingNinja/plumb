import Foundation
import PlumbClient
@testable import PlumbRender
import Testing

@Suite("ReaderSession wrap code lines")
@MainActor
struct ReaderSessionWrapCodeTests {
    @Test func wrappingRebuildsOnlyWhenTheChoiceChanges() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        let session = harness.session
        // Code scrolls sideways by default (APP_DESIGN §5.3.2); wrapping is the choice.
        #expect(!session.context.wrapCode)
        let builds = harness.renderer.record.builds
        session.setWrapCode(false)
        await session.settled()
        #expect(harness.renderer.record.builds == builds)
        session.setWrapCode(true)
        await session.settled()
        #expect(session.context.wrapCode)
        #expect(harness.renderer.record.builds == builds + 1)
        #expect(harness.renderer.record.contexts.last?.wrapCode == true)
    }

    @Test func aCodeBlocksFormatChoiceRebuildsOnceAndIsKeptByLaterRebuilds() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        let session = harness.session
        let builds = harness.renderer.record.builds
        session.setCodeFormat(blockID: "b1", formatted: false)
        await session.settled()
        #expect(session.context.codeFormat == ["b1": false])
        #expect(harness.renderer.record.builds == builds + 1)
        session.setCodeFormat(blockID: "b1", formatted: false)
        await session.settled()
        #expect(harness.renderer.record.builds == builds + 1)
        session.setWrapCode(true)
        await session.settled()
        #expect(harness.renderer.record.contexts.last?.codeFormat == ["b1": false])
    }
}
