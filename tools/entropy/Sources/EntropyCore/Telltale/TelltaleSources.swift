import Foundation

/// Deterministic generated Swift/C sources. Revision `r` of a file is revision `r - 1` plus one more function, so
/// a revision commit looks like a small extension. Every function derives from (seed, path, index) alone.
enum TelltaleSources {
    static func isSource(_ path: String) -> Bool {
        ["swift", "c", "h", "cpp", "ts"].contains(path.split(separator: ".").last.map(String.init) ?? "")
    }

    static func target(of path: String) -> String? {
        let parts = path.split(separator: "/")
        guard parts.count >= 3, parts[0] == "Sources" else { return nil }
        return String(parts[1])
    }

    /// The text of `path` at `revision` (0 = as created).
    static func text(path: String, seed: UInt64, revision: Int) -> String {
        path.hasSuffix(".c") ? cText(path: path, seed: seed, revision: revision)
            : swiftText(path: path, seed: seed, revision: revision)
    }

    private static func fileStem(_ path: String) -> String {
        let file = path.split(separator: "/").last.map(String.init) ?? path
        return String(file.split(separator: ".").first ?? "")
    }

    private static func swiftText(path: String, seed: UInt64, revision: Int) -> String {
        let name = fileStem(path)
        var rng = SeededRNG(seed: seed, label: "src-head:" + path)
        let field = TelltaleWords.pick(rng: &rng, TelltaleWords.nouns)
        var out = "import Foundation\n\n/// Generated sample code for the telltale fixture: \(name).\n"
        out += "public struct \(name) {\n"
        out += "    public var \(field)Gain: Int\n\n"
        out += "    public init(\(field)Gain: Int = \(rng.int(in: 2 ... 9))) {\n"
        out += "        self.\(field)Gain = \(field)Gain\n    }\n"
        var used = Set<String>()
        for index in 0 ..< 2 + revision {
            var fn = SeededRNG(seed: seed, label: "src-fn:\(path):\(index)")
            var verb = TelltaleWords.pick(rng: &fn, TelltaleWords.verbs)
            var noun = TelltaleWords.pick(rng: &fn, TelltaleWords.nouns)
            while !used.insert(verb + noun).inserted {
                verb = TelltaleWords.pick(rng: &fn, TelltaleWords.verbs)
                noun = TelltaleWords.pick(rng: &fn, TelltaleWords.nouns)
            }
            let scale = fn.int(in: 2 ... 12)
            let offset = fn.int(in: 1 ... 40)
            out += "\n    public func \(verb)\(TelltaleWords.pascal([noun]))(_ value: Int) -> Int {\n"
            out += "        (value &* \(scale) &+ \(offset)) / \(field)Gain\n    }\n"
        }
        return out + "}\n"
    }

    private static func cText(path: String, seed: UInt64, revision: Int) -> String {
        let stem = fileStem(path)
        var out = "#include <stdint.h>\n#include \"can_decoder.h\"\n\n/* Generated sample code for the telltale fixture: \(stem). */\n"
        var used = Set<String>()
        for index in 0 ..< 2 + revision {
            var fn = SeededRNG(seed: seed, label: "src-fn:\(path):\(index)")
            var verb = TelltaleWords.pick(rng: &fn, TelltaleWords.verbs)
            var noun = TelltaleWords.pick(rng: &fn, TelltaleWords.nouns)
            while !used.insert(verb + noun).inserted {
                verb = TelltaleWords.pick(rng: &fn, TelltaleWords.verbs)
                noun = TelltaleWords.pick(rng: &fn, TelltaleWords.nouns)
            }
            let version = fn.int(in: 1 ... 3)
            let scale = fn.int(in: 2 ... 12)
            let offset = fn.int(in: 1 ... 40)
            out += "\nint32_t \(stem)_\(verb)_\(noun)_v\(version)(int32_t value) {\n"
            out += "    return (value * \(scale) + \(offset)) / \(scale + 1);\n}\n"
        }
        return out
    }
}

extension TelltaleWords {
    static func pick(rng: inout SeededRNG, _ items: [String]) -> String {
        rng.pick(items)
    }
}
