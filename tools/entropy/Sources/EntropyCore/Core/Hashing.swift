import CryptoKit
import Foundation

/// FNV-1a 64-bit: a stable string hash (Swift's `hashValue` is randomised per process and must never be used).
public enum FNV1a {
    public static func hash64(_ text: String) -> UInt64 {
        hash64(Array(text.utf8))
    }

    public static func hash64(_ bytes: some Sequence<UInt8>) -> UInt64 {
        var hash: UInt64 = 0xCBF2_9CE4_8422_2325
        for byte in bytes {
            hash ^= UInt64(byte)
            hash &*= 0x0000_0100_0000_01B3
        }
        return hash
    }
}

public enum Digest {
    public static func sha256(_ data: Data) -> Data {
        Data(SHA256.hash(data: data))
    }

    public static func sha256Hex(_ data: Data) -> String {
        hex(sha256(data))
    }

    public static func sha256Hex(_ text: String) -> String {
        sha256Hex(Data(text.utf8))
    }

    public static func hex(_ bytes: some Sequence<UInt8>) -> String {
        let digits = Array("0123456789abcdef".utf8)
        var out = [UInt8]()
        for byte in bytes {
            out.append(digits[Int(byte >> 4)])
            out.append(digits[Int(byte & 0x0F)])
        }
        return String(decoding: out, as: UTF8.self)
    }
}

/// RFC 4648 base32, lowercase, unpadded: the same alphabet as PlumbCore (decisions/m0-base32-alphabet.md).
public enum Base32 {
    private static let alphabet = Array("abcdefghijklmnopqrstuvwxyz234567".utf8)

    public static func encode(_ bytes: some Sequence<UInt8>) -> String {
        var out = [UInt8]()
        var buffer: UInt32 = 0
        var bits = 0
        for byte in bytes {
            buffer = (buffer << 8) | UInt32(byte)
            bits += 8
            while bits >= 5 {
                out.append(alphabet[Int((buffer >> UInt32(bits - 5)) & 0x1F)])
                bits -= 5
            }
            buffer &= (1 << UInt32(bits)) - 1
        }
        if bits > 0 {
            out.append(alphabet[Int((buffer << UInt32(5 - bits)) & 0x1F)])
        }
        return String(decoding: out, as: UTF8.self)
    }
}

public enum ObjectFormat: String, Sendable, Codable {
    case sha1, sha256
}

/// Git object ids computed in-process (they equal `git hash-object`).
public enum GitObject {
    public static func blobOID(_ content: Data, format: ObjectFormat = .sha1) -> String {
        var object = Data("blob \(content.count)\0".utf8)
        object.append(content)
        switch format {
        case .sha1: return Digest.hex(Insecure.SHA1.hash(data: object))
        case .sha256: return Digest.sha256Hex(object)
        }
    }
}
