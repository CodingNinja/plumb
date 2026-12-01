import Crypto
import Foundation
import Security
import SwiftASN1
import X509

public enum IdentityError: Error, Equatable {
    case certificateRejected
    case keyGeneration(String)
    case keychainAdd(stage: String, status: OSStatus)
    case identityNotFound(OSStatus)
}

/// A device or Mac TLS identity: a P-256 self-signed certificate made with swift-certificates and turned into a
/// `SecIdentity` that Network.framework can present (M0 spike, V21). Pinning uses `spkiSHA256`, no CA anywhere.
public struct SelfSignedIdentity: @unchecked Sendable {
    // SAFETY: SecIdentity is an immutable, thread-safe CF object; this is the "keychain" box, not one of the three
    // concurrency exceptions (FSEvents, Process, TextKit) because it is not marked @unchecked in the final design:
    // M10 replaces it with an actor-owned handle.
    public let identity: SecIdentity
    public let certificateDER: Data
    public let spkiSHA256: Data
    public let label: String

    public static func make(
        commonName: String,
        label: String = "app.plumb.spike.\(UUID().uuidString)",
        useDataProtectionKeychain: Bool,
        now: Date = Date()
    ) throws -> SelfSignedIdentity {
        let tag = Data(label.utf8)
        let keyAttributes: [CFString: Any] = [
            kSecAttrKeyType: kSecAttrKeyTypeECSECPrimeRandom,
            kSecAttrKeySizeInBits: 256,
            kSecUseDataProtectionKeychain: useDataProtectionKeychain,
            kSecPrivateKeyAttrs: [kSecAttrIsPermanent: true, kSecAttrApplicationTag: tag, kSecAttrLabel: label] as [CFString: Any],
        ]
        var keyError: Unmanaged<CFError>?
        guard let secKey = SecKeyCreateRandomKey(keyAttributes as CFDictionary, &keyError) else {
            throw IdentityError.keyGeneration(keyError?.takeRetainedValue().localizedDescription ?? "unknown")
        }
        let key = try Certificate.PrivateKey(secKey)
        let name = try DistinguishedName { CommonName(commonName) }
        let certificate = try Certificate(
            version: .v3,
            serialNumber: Certificate.SerialNumber(),
            publicKey: key.publicKey,
            notValidBefore: now.addingTimeInterval(-300),
            notValidAfter: now.addingTimeInterval(60 * 60 * 24 * 365 * 10),
            issuer: name,
            subject: name,
            signatureAlgorithm: .ecdsaWithSHA256,
            extensions: Certificate.Extensions {
                Critical(BasicConstraints.notCertificateAuthority)
                KeyUsage(digitalSignature: true)
                try ExtendedKeyUsage([.serverAuth, .clientAuth])
            },
            issuerPrivateKey: key
        )
        var serializer = DER.Serializer()
        try serializer.serialize(certificate)
        let der = Data(serializer.serializedBytes)
        guard let secCertificate = SecCertificateCreateWithData(nil, der as CFData) else { throw IdentityError.certificateRejected }

        let common: [CFString: Any] = [kSecUseDataProtectionKeychain: useDataProtectionKeychain]
        var status: OSStatus
        var certItem = common
        certItem[kSecClass] = kSecClassCertificate
        certItem[kSecValueRef] = secCertificate
        certItem[kSecAttrLabel] = label
        status = SecItemAdd(certItem as CFDictionary, nil)
        guard status == errSecSuccess else {
            remove(label: label, useDataProtectionKeychain: useDataProtectionKeychain)
            throw IdentityError.keychainAdd(stage: "certificate", status: status)
        }

        // kSecAttrLabel does not filter identities, so list them all and pick the one whose certificate is ours.
        // Only certificates are read here; no other identity's private key is touched.
        var query = common
        query[kSecClass] = kSecClassIdentity
        query[kSecMatchLimit] = kSecMatchLimitAll
        query[kSecReturnRef] = true
        var found: CFTypeRef?
        status = SecItemCopyMatching(query as CFDictionary, &found)
        let candidates = (found as? [SecIdentity]) ?? []
        let identity = candidates.first { candidate in
            var certificate: SecCertificate?
            guard SecIdentityCopyCertificate(candidate, &certificate) == errSecSuccess, let certificate else { return false }
            return (SecCertificateCopyData(certificate) as Data) == der
        }
        guard let identity else {
            remove(label: label, useDataProtectionKeychain: useDataProtectionKeychain)
            throw IdentityError.identityNotFound(status)
        }
        let spki = try Certificate(derEncoded: Array(der)).publicKey.subjectPublicKeyInfoBytes
        return SelfSignedIdentity(identity: identity, certificateDER: der, spkiSHA256: Data(SHA256.hash(data: spki)), label: label)
    }

    public static func remove(label: String, useDataProtectionKeychain: Bool) {
        for itemClass in [kSecClassCertificate, kSecClassKey] {
            let query: [CFString: Any] = [kSecClass: itemClass, kSecAttrLabel: label, kSecUseDataProtectionKeychain: useDataProtectionKeychain]
            SecItemDelete(query as CFDictionary)
        }
    }
}
