import Foundation
import PlumbClient
import PlumbRender
@testable import PlumbShell
import Testing

@Suite("Link opener")
@MainActor
struct LinkOpenerTests {
    final class Calls {
        var events: [String] = []
    }

    private func opener(_ calls: Calls, preference: LinkOpenPreference = .sameTab, tabs: Bool = true) -> LinkOpener {
        LinkOpener(
            host: LinkOpener.Host(
                sameTab: { calls.events.append("same \($0) \($1 ?? "-")") },
                newTab: tabs ? { calls.events.append("tab \($0) \($1 ?? "-")") } : nil,
                newWindow: { calls.events.append("window \($0) \($1 ?? "-")") },
                source: { calls.events.append("source \($0) \($1.map(String.init) ?? "-") \($2 ?? "-")") },
                external: { calls.events.append("external \($0.absoluteString)") }
            ),
            preference: { preference }
        )
    }

    @Test func aPlainClickFollowsThePreference() {
        for (preference, expected) in [(LinkOpenPreference.sameTab, "same d_1 intro"), (.newTab, "tab d_1 intro"), (.newWindow, "window d_1 intro")] {
            let calls = Calls()
            opener(calls, preference: preference).open(target: .document(docUID: "d_1", anchor: "intro"))
            #expect(calls.events == [expected])
        }
    }

    @Test func modifiersWinOverThePreference() {
        let calls = Calls()
        let opener = opener(calls, preference: .newWindow)
        opener.open(target: .document(docUID: "d_1", anchor: nil), modifiers: .command)
        opener.open(target: .document(docUID: "d_1", anchor: nil), modifiers: .option)
        opener.open(target: .document(docUID: "d_1", anchor: nil), modifiers: [.option, .command])
        #expect(calls.events == ["tab d_1 -", "window d_1 -", "window d_1 -"])
    }

    @Test func withoutTabsANewTabFallsBackToTheSameTab() {
        let calls = Calls()
        let placement = opener(calls, tabs: false).open(target: .document(docUID: "d_1", anchor: nil), modifiers: .command)
        #expect(placement == .sameTab)
        #expect(calls.events == ["same d_1 -"])
    }

    @Test func sourcesAndExternalAddressesIgnoreThePlacement() throws {
        let calls = Calls()
        let opener = opener(calls, preference: .newWindow)
        #expect(opener.open(target: .source(path: "a/b.swift", line: 12, symbol: nil), modifiers: .option) == nil)
        let url = try #require(URL(string: "https://example.com/x"))
        opener.open(target: .external(url), modifiers: .command)
        #expect(calls.events == ["source a/b.swift 12 -", "external https://example.com/x"])
    }

    @Test func thePreferenceKeyAndValuesAreStable() throws {
        #expect(LinkOpenPreference.key == "reader.openLinksIn")
        #expect(LinkOpenPreference.allCases.map(\.rawValue) == ["sameTab", "newTab", "newWindow"])
        let suite = try #require(UserDefaults(suiteName: "plumb.linkopener.\(UUID().uuidString)"))
        #expect(LinkOpenPreference.current(in: suite) == .sameTab)
        suite.set("newTab", forKey: LinkOpenPreference.key)
        #expect(LinkOpenPreference.current(in: suite) == .newTab)
        suite.set("bogus", forKey: LinkOpenPreference.key)
        #expect(LinkOpenPreference.current(in: suite) == .sameTab)
    }

    @Test func readerActionsMapToDestinations() throws {
        #expect(LinkDestination(.openDocument(docUID: "d", anchor: "a")) == .document(docUID: "d", anchor: "a"))
        #expect(LinkDestination(.openSource(path: "p", line: 3, symbol: "S")) == .source(path: "p", line: 3, symbol: "S"))
        #expect(LinkDestination(.goToAnchor("x")) == nil)
        #expect(LinkDestination(.unavailable(reason: "no")) == nil)
        #expect(LinkDestination(.none) == nil)
    }
}
