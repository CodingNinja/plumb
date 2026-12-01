import Foundation
import Security
import Testing
@testable import PlumbCompanion

@Suite("PlumbCompanion identity spike")
struct IdentitySpikeTests {
    @Test func makesASecIdentityFromASwiftCertificatesCertificate() throws {
        #if os(macOS)
            let useDataProtection = false
        #else
            let useDataProtection = true
        #endif
        let made = try SelfSignedIdentity.make(commonName: "Plumb test identity", useDataProtectionKeychain: useDataProtection)
        defer { SelfSignedIdentity.remove(label: made.label, useDataProtectionKeychain: useDataProtection) }

        var certificate: SecCertificate?
        #expect(SecIdentityCopyCertificate(made.identity, &certificate) == errSecSuccess)
        #expect(certificate.map { SecCertificateCopyData($0) as Data } == made.certificateDER)
        var privateKey: SecKey?
        #expect(SecIdentityCopyPrivateKey(made.identity, &privateKey) == errSecSuccess)
        #expect(privateKey != nil)
        #expect(made.spkiSHA256.count == 32)

        // The identity can sign: proves the private key is usable, not just present.
        let message = Data("pair-v1".utf8)
        var error: Unmanaged<CFError>?
        let signature = try SecKeyCreateSignature(#require(privateKey), .ecdsaSignatureMessageX962SHA256, message as CFData, &error)
        #expect(signature != nil)
    }
}
