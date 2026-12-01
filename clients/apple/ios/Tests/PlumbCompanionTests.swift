import PlumbCompanion
import PlumbCore
import Security
import Testing

@Suite("PlumbCompanion")
struct PlumbCompanionTests {
    @Test func brandName() {
        #expect(Brand.name == "Plumb")
    }

    @Test func documentCountPluralsRenderFromTheCatalog() {
        #expect(String(localized: PlumbText.documentCount(2)) == "2 documents")
    }
}

@Suite("SecIdentity on iOS (V21, V44)")
struct IdentityOnIOSTests {
    @Test func makesAUsableSecIdentityInTheSimulatorKeychain() throws {
        let made = try SelfSignedIdentity.make(commonName: "Plumb iOS test identity", useDataProtectionKeychain: true)
        defer { SelfSignedIdentity.remove(label: made.label, useDataProtectionKeychain: true) }
        var key: SecKey?
        #expect(SecIdentityCopyPrivateKey(made.identity, &key) == errSecSuccess)
        #expect(key != nil)
        #expect(made.spkiSHA256.count == 32)
    }
}
