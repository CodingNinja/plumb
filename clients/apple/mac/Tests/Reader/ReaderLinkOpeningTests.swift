import AppKit
import PlumbRender
import PlumbShell
import Testing
@testable import Plumb

@Suite("Reader links: modifiers and destinations")
struct ReaderLinkOpeningTests {
    @Test func clickModifiersMapToTheOpenersConventions() {
        #expect(LinkClickModifiers([]) == [])
        #expect(LinkClickModifiers(.command) == .command)
        #expect(LinkClickModifiers(.option) == .option)
        #expect(LinkClickModifiers([.command, .option, .shift]) == [.command, .option], "Shift is not part of the convention")
        #expect(LinkOpener.placement(modifiers: LinkClickModifiers([.command, .option]), preference: .sameTab) == .newWindow)
    }

    @Test func onlyActionsThatLeaveThePageBecomeDestinations() {
        #expect(LinkDestination(.openDocument(docUID: "d_1", anchor: nil)) != nil)
        #expect(LinkDestination(.goToAnchor("x")) == nil)
        #expect(LinkDestination(.unavailable(reason: "Broken link: there is no such file.")) == nil)
    }
}
