import Foundation

/// Shared helpers of the refusals, injection and secrets profiles. Secret-shaped strings are never written in
/// source: `SecretTokens` assembles them at run time from the seeded RNG, with the provider prefix split in parts.
enum SecretTokens {
    private static let upperDigits = Array("ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789")
    private static let alphanumeric = Array("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789")

    private static func characters(_ alphabet: [Character], count: Int, rng: inout SeededRNG) -> String {
        String((0 ..< count).map { _ in alphabet[rng.int(in: 0 ..< alphabet.count)] })
    }

    /// An AWS access key id: the 4-letter family prefix plus 16 of [0-9A-Z] (§13.4).
    static func awsAccessKey(rng: inout SeededRNG) -> String {
        ["AK", "IA"].joined() + characters(upperDigits, count: 16, rng: &rng)
    }

    /// A GitHub personal access token: the classic prefix plus 36 alphanumerics.
    static func githubToken(rng: inout SeededRNG) -> String {
        ["gh", "p", "_"].joined() + characters(alphanumeric, count: 36, rng: &rng)
    }

    /// A random 32-character value for `.env` entries (no provider prefix).
    static func opaqueValue(rng: inout SeededRNG) -> String {
        characters(alphanumeric, count: 32, rng: &rng)
    }

    /// The first 4 and last 4 characters; the rest as `*`. The only form that may reach expectations.json.
    static func masked(_ token: String) -> String {
        guard token.count > 8 else { return String(repeating: "*", count: token.count) }
        return String(token.prefix(4)) + String(repeating: "*", count: token.count - 8) + String(token.suffix(4))
    }
}

/// Plans one-commit-per-slot histories for the compact profile repositories.
enum ProfileKit {
    static let mara = Identity.humans[0]
    static let theo = Identity.humans[1]
    static let priya = Identity.humans[2]

    /// Claims `slot` with a commit that writes `files` (path, text).
    static func put(_ repo: RepoPlan, slot: Int, author: Identity, _ message: String,
                    _ files: [(path: String, text: String)]) {
        repo.commit(at: .slot(slot), CommitMeta(author: author, message: message))
        for file in files { repo.write(file.path, file.text, at: .slot(slot)) }
    }

    static func object(_ pairs: KeyValuePairs<String, JSONValue>) -> [String: JSONValue] {
        var result: [String: JSONValue] = [:]
        for (key, value) in pairs { result[key] = value }
        return result
    }
}
