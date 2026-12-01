import Foundation
import Testing
@testable import PlumbShell

/// fp-63c: the one public domain (decisions/0007) reaches Help and Send Feedback only through Info.plist.
@Suite("HelpLinks")
struct HelpLinksTests {
    /// The repository root, found from this file's path (Tests/PlumbShellTests/Commands/ is 8 levels below it).
    private var root: URL {
        var url = URL(fileURLWithPath: #filePath)
        for _ in 0..<8 { url = url.deletingLastPathComponent() }
        return url
    }

    private func read(_ path: String) throws -> String {
        try String(contentsOf: root.appendingPathComponent(path), encoding: .utf8)
    }

    private func configuredDomain() throws -> String {
        let data = try Data(contentsOf: root.appendingPathComponent("config/public-site.json"))
        let object = try JSONSerialization.jsonObject(with: data) as? [String: Any]
        return try #require(object?["domain"] as? String)
    }

    @Test("the help page and feedback address are built from the domain")
    func linksFollowDomain() {
        #expect(HelpLinks.helpURL(domain: "example.test").absoluteString == "https://example.test/help")
        #expect(HelpLinks.feedbackAddress(domain: "example.test") == "feedback@example.test")
    }

    @Test("a build without the setting falls back to a domain that can never resolve")
    func missingSetting() {
        // The test runner's own bundle has no PlumbPublicDomain key.
        #expect(HelpLinks.resolveDomain(bundle: .main) == HelpLinks.missingDomain)
        #expect(HelpLinks.resolveDomain(value: "$(PLUMB_PUBLIC_DOMAIN)") == HelpLinks.missingDomain)
        #expect(HelpLinks.resolveDomain(value: "  ") == HelpLinks.missingDomain)
        #expect(HelpLinks.missingDomain.hasSuffix(".invalid"))
        #expect(HelpLinks.help.host == HelpLinks.missingDomain)
    }

    @Test("an Info.plist value that names the domain is read as is")
    func namedDomain() {
        #expect(HelpLinks.resolveDomain(value: "example.test") == "example.test")
    }

    @Test("Info.plist passes the build setting through; project.yml and make gen fill it from config/public-site.json")
    func oneSettingChain() throws {
        #expect(try configuredDomain().isEmpty == false)
        let plist = try read("clients/apple/mac/Resources/Info.plist")
        #expect(plist.contains("<key>PlumbPublicDomain</key>"))
        #expect(plist.contains("<string>$(PLUMB_PUBLIC_DOMAIN)</string>"))
        #expect(try read("clients/apple/project.yml").contains("PLUMB_PUBLIC_DOMAIN: ${PLUMB_PUBLIC_DOMAIN}"))
        #expect(try read("Makefile").contains("PLUMB_PUBLIC_DOMAIN=\"$$(config/public-domain.sh)\""))
    }

    @Test("the domain is written in config/public-site.json only: project.yml and Info.plist never spell it")
    func domainWrittenOnce() throws {
        let domain = try configuredDomain()
        for file in ["clients/apple/project.yml", "clients/apple/mac/Resources/Info.plist"] {
            #expect(try read(file).contains(domain) == false, "\(file) must not spell the domain")
        }
    }
}
