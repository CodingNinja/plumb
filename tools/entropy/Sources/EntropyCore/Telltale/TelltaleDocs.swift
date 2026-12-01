import Foundation

/// Plain-prose filler docs. They state facts in the declarative voice: no hedges, no directives, no numbers,
/// no code paths, and links only to other filler pages (and the hub), so they plant nothing.
enum TelltaleDocs {
    static let hubPath = "docs/index.md"

    struct Page {
        var path: String
        var slug: String
    }

    static func relativeLink(from: String, to: String) -> String {
        let fromParts = from.split(separator: "/").dropLast().map(String.init)
        let toParts = to.split(separator: "/").map(String.init)
        var shared = 0
        while shared < fromParts.count, shared < toParts.count - 1, fromParts[shared] == toParts[shared] { shared += 1 }
        let ups = Array(repeating: "..", count: fromParts.count - shared)
        return (ups + toParts[shared...]).joined(separator: "/")
    }

    static func hub(pages: [Page]) -> String {
        var out = "# Documentation index\n\nThis page lists the working notes, guides and references of the telltale project.\n"
        for area in TelltaleWords.areas {
            let inArea = pages.filter { $0.path.hasPrefix("docs/\(area)/") }.sorted { $0.path < $1.path }
            if inArea.isEmpty { continue }
            out += "\n## \(TelltaleWords.title(area))\n\n"
            for page in inArea {
                out += "- [\(TelltaleWords.title(page.slug))](\(relativeLink(from: hubPath, to: page.path)))\n"
            }
        }
        return out
    }

    private static let openers = [
        "The {a} {n} feeds readings from the {n2} into the logging loop.",
        "Each {n} on the boat has a {a} {n2} that the crew checks at the dock.",
        "The telemetry stack treats the {n} as a {a} source and records every reading.",
        "A {a} {n} sits beside the {n2} and reports on a fixed schedule.",
        "The crew keeps the {n} and the {n2} in the same {a} group.",
    ]

    private static let middles = [
        "Readings from the {n} are scaled once and stored with the time they were taken.",
        "The {a} {n} reports its state to the dashboard whenever the {n2} changes.",
        "Operators compare the {n} against the {n2} before each outing.",
        "The project records the {n} next to the {n2} so that both can be reviewed together.",
        "A {a} filter sits between the {n} and the {n2} to keep the display calm.",
        "The {n} is calibrated at the start of the season and again after any repair.",
        "Changes to the {n} are described in the release notes for the {topic} work.",
    ]

    private static let closers = [
        "The {topic} pages describe how the {n} fits into the wider system.",
        "Questions about the {n} go to the person who owns {topic}.",
        "The {a} {n} is covered again in the {topic} review.",
        "The team keeps the {n} and {n2} settings in version control.",
    ]

    private static func sentence(_ templates: [String], _ rng: inout SeededRNG) -> String {
        var text = rng.pick(templates)
        text = text.replacingOccurrences(of: "{a}", with: rng.pick(TelltaleWords.adjectives))
        text = text.replacingOccurrences(of: "{n2}", with: rng.pick(TelltaleWords.nouns))
        text = text.replacingOccurrences(of: "{n}", with: rng.pick(TelltaleWords.nouns))
        return text.replacingOccurrences(of: "{topic}", with: rng.pick(TelltaleWords.topics))
    }

    private static func paragraph(_ rng: inout SeededRNG) -> String {
        var sentences = [sentence(openers, &rng)]
        for _ in 0 ..< rng.int(in: 1 ... 3) { sentences.append(sentence(middles, &rng)) }
        sentences.append(sentence(closers, &rng))
        return sentences.joined(separator: " ")
    }

    /// A page that links back to the hub and to `related` (earlier pages only).
    static func page(_ page: Page, seed: UInt64, related: [Page]) -> String {
        var rng = SeededRNG(seed: seed, label: "doc:" + page.path)
        var out = "# \(TelltaleWords.title(page.slug))\n\n\(paragraph(&rng))\n\n## Details\n\n\(paragraph(&rng))\n"
        if rng.chance(1, in: 2) { out += "\n\(paragraph(&rng))\n" }
        out += "\n## Related\n\n- [Documentation index](\(relativeLink(from: page.path, to: hubPath)))\n"
        for other in related {
            out += "- [\(TelltaleWords.title(other.slug))](\(relativeLink(from: page.path, to: other.path)))\n"
        }
        return out
    }
}
