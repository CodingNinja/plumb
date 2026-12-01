import Foundation
@testable import PlumbShell
import Testing

@Suite("PlumbLink")
struct PlumbLinkTests {
    static let links: [(String, PlumbLink)] = [
        ("plumb://repo/telltale", PlumbLink(target: .repository(repoID: "telltale"))),
        ("plumb://repo/telltale/doc/d-1#intro", PlumbLink(target: .document(repoID: "telltale", docUID: "d-1", anchor: "intro"))),
        ("plumb://repo/telltale/doc/d-1", PlumbLink(target: .document(repoID: "telltale", docUID: "d-1", anchor: nil))),
        ("plumb://repo/telltale/system/auth", PlumbLink(target: .system(repoID: "telltale", key: "auth"))),
        ("plumb://repo/telltale/decision/D-12", PlumbLink(target: .decision(repoID: "telltale", key: "D-12"))),
        ("plumb://repo/telltale/finding/fp123", PlumbLink(target: .finding(repoID: "telltale", fingerprint: "fp123"))),
        ("plumb://proposal/p-9", PlumbLink(target: .proposal(id: "p-9"))),
        ("plumb://repo/telltale/doc/d-1@abc123#intro?snapshot=s1".replacingOccurrences(of: "#intro?snapshot=s1", with: "?snapshot=s1#intro"),
         PlumbLink(target: .document(repoID: "telltale", docUID: "d-1", anchor: "intro"), snapshot: "s1", commit: "abc123")),
        ("plumb://repo/telltale/system/auth@abc", PlumbLink(target: .system(repoID: "telltale", key: "auth"), commit: "abc")),
        ("plumb://proposal/p-9?snapshot=s2", PlumbLink(target: .proposal(id: "p-9"), snapshot: "s2")),
    ]

    @Test(arguments: links)
    func parsesAndFormats(string: String, link: PlumbLink) {
        #expect(PlumbLink(string: string) == link)
        #expect(link.url.absoluteString == string)
    }

    @Test func specialCharactersRoundTrip() {
        let link = PlumbLink(
            target: .document(repoID: "my repo", docUID: "a/b@c", anchor: "Héading 2"), snapshot: "s&1", commit: "x@y"
        )
        #expect(PlumbLink(url: link.url) == link)
    }

    @Test(arguments: [
        "https://repo/telltale", "plumb://", "plumb://repo", "plumb://repo/", "plumb://repo/telltale/doc",
        "plumb://repo/telltale/widget/x", "plumb://repo/telltale/doc/a/b", "plumb://proposal", "plumb://proposal/a/b",
        "plumb://elsewhere/x", "plumb://repo/telltale/doc/d@", "plumb://repo/telltale?snapshot=",
        "plumb://repo/telltale?other=1", "plumb://repo/telltale/system/auth#frag", "plumb://repo/telltale/doc//x",
        "not a url",
    ])
    func malformedReturnsNil(string: String) {
        #expect(PlumbLink(string: string) == nil)
    }

    @Test func routes() {
        #expect(PlumbLink(target: .system(repoID: "r", key: "k")).route == WindowRoute(repo: .repo(id: "r"), destination: .systems))
        #expect(PlumbLink(target: .decision(repoID: "r", key: "k")).route.destination == .decisions)
        #expect(PlumbLink(target: .finding(repoID: "r", fingerprint: "f")).route.destination == .findings(nil))
        #expect(PlumbLink(target: .document(repoID: "r", docUID: "d", anchor: nil), commit: "abc").route
            == WindowRoute(repo: .repo(id: "r"), scope: .commit(id: "abc", tag: nil), destination: .documents))
        #expect(PlumbLink(target: .proposal(id: "p")).route == WindowRoute(repo: .all))
    }
}
