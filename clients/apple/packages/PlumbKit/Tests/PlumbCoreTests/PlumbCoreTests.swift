import Foundation
import Testing
@testable import PlumbCore

@Suite("PlumbCore")
struct PlumbCoreTests {
    @Test func brandName() {
        #expect(Brand.name == "Plumb")
    }

    @Test func base32MatchesRFC4648Vectors() {
        #expect(Base32.encode(Array("".utf8)) == "")
        #expect(Base32.encode(Array("f".utf8)) == "my")
        #expect(Base32.encode(Array("fo".utf8)) == "mzxq")
        #expect(Base32.encode(Array("foobar".utf8)) == "mzxw6ytboi")
    }

    @Test func docUIDIsStableAndTwentyCharacters() {
        let a = DocUID.committed(originCommitOID: "abc123", originPath: "docs/a.md")
        let b = DocUID.committed(originCommitOID: "abc123", originPath: "docs/a.md")
        let c = DocUID.committed(originCommitOID: "abc123", originPath: "docs/b.md")
        #expect(a == b)
        #expect(a != c)
        #expect(a.rawValue.hasPrefix("d_"))
        #expect(a.rawValue.count == 22)
    }

    @Test func branchOnlyAndProvisionalPrefixes() {
        #expect(DocUID.branchOnly(repoID: "r", path: "p.md", firstCommitOID: "c").rawValue.hasPrefix("b_"))
        #expect(DocUID.provisional(repoID: "r", path: "p.md", firstSeen: Date(timeIntervalSince1970: 0)).rawValue.hasPrefix("p_"))
    }

    @Test func repoPathRejectsEscapes() {
        #expect(RepoPath(rawValue: "docs/a.md") != nil)
        #expect(RepoPath(rawValue: "/etc/passwd") == nil)
        #expect(RepoPath(rawValue: "docs/../../x") == nil)
        #expect(RepoPath(rawValue: "") == nil)
    }

    @Test func fingerprintIsSha256Hex() {
        let fp = Fingerprint.finding(ruleID: "link.broken", subjectKey: "d_x", evidenceKey: "L12")
        #expect(fp.count == 64)
        #expect(fp == Fingerprint.finding(ruleID: "link.broken", subjectKey: "d_x", evidenceKey: "L12"))
    }

    @Test func enumRawValuesMatchTheSchema() {
        #expect(Intent.designProposal.rawValue == "design_proposal")
        #expect(Lifecycle.needsReview.rawValue == "needs_review")
        #expect(Authority.sourceOfTruth.rawValue == "source_of_truth")
        #expect(FindingState.intentionalException.rawValue == "intentional_exception")
        #expect(Severity.critical > Severity.high)
        #expect(Basis.allCases.count == 5)
    }

    @Test func fixedClockNeverMoves() throws {
        let clock = try #require(FixedClock(iso8601: "2026-11-13T09:00:00Z"))
        #expect(clock.now() == clock.now())
        #expect(clock.nowMilliseconds() == 1_794_560_400_000)
    }

    @Test func cloudMirrorFollowsEntitlementsThenCompileFlag() {
        #expect(FeatureFlags.cloudMirror(entitlements: { _ in true }))
        #expect(!FeatureFlags.cloudMirror(entitlements: { _ in false }))
        #if !PLUMB_CLOUD_MIRROR
            #expect(!FeatureFlags.cloudMirror(entitlements: { _ in nil }))
        #endif
    }

    /// PlumbKit builds with `--build-system swiftbuild`, which compiles the String Catalog (decisions/m6b-01-swiftbuild.md),
    /// so the plural variants the template helper relies on are checked at runtime.
    @Test func catalogResolvesPluralVariantsForDocumentCount() {
        func text(_ count: Int) -> String {
            var resource = PlumbText.documentCount(count)
            resource.locale = Locale(identifier: "en")
            return String(localized: resource)
        }
        #expect(text(1) == "1 document")
        #expect(text(2) == "2 documents")
    }

    @Test func agentTextIsEnglish() {
        #expect(AgentText.trustNotice.hasPrefix("Repository content"))
    }
}
