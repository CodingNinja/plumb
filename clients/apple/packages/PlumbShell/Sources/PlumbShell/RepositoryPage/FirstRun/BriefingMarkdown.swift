import Foundation
import PlumbClient

/// Writes a repository briefing as a Markdown document a person can keep, share or give to an AI assistant.
/// Plain sentences only: the same words the Briefing page uses.
enum BriefingMarkdown {
    static func render(_ b: RepoBriefing, repoName: String?, now: Date = Date()) -> String {
        var out: [String] = []
        let name = repoName ?? FirstRunText.plain("firstrun.export.thisRepository")
        out.append("# " + String(localized: FirstRunText.string("firstrun.export.title \(name)")))
        out.append("")
        out.append("_" + String(localized: FirstRunText.string("firstrun.export.byline \(now.formatted(date: .long, time: .shortened))")) + "_")
        out.append("")
        if let aha = b.aha {
            out.append("**\(aha.headline)**")
            out.append("")
            out.append(aha.detail)
            for example in aha.examples { out.append("- `\(example)`") }
            out.append("")
        }
        out.append(String(localized: FirstRunText.string("firstrun.export.found \(Int(b.docsFound))")))
        out.append("")
        if let purpose = b.purpose {
            section(&out, "firstrun.export.purpose")
            out.append("> " + purpose.quote.replacingOccurrences(of: "\n", with: "\n> "))
            out.append("")
            out.append("— `\(purpose.sourcePath)`")
            out.append("")
        }
        if !b.strata.isEmpty {
            section(&out, "firstrun.export.kinds")
            for s in b.strata { out.append("- \(s.intent): \(s.count)") }
            out.append("")
        }
        if !b.systems.isEmpty {
            section(&out, "firstrun.export.systems")
            for s in b.systems {
                out.append("- **\(s.name)**: " + String(localized: FirstRunText.string("firstrun.export.systemCounts \(Int(s.docs)) \(Int(s.code))")))
            }
            out.append("")
        }
        if !b.readFirst.isEmpty {
            section(&out, "firstrun.export.readFirst")
            for (i, r) in b.readFirst.enumerated() {
                out.append("\(i + 1). `\(r.path)`: \(r.reason)")
            }
            out.append("")
        }
        if b.decisions.total > 0 {
            section(&out, "firstrun.export.decisions")
            out.append(String(localized: FirstRunText.string("firstrun.export.decisionCount \(Int(b.decisions.total))")))
            out.append("")
        }
        lines(&out, "firstrun.export.activeWork", b.activeWork)
        lines(&out, "firstrun.export.thinSpots", b.thinSpots)
        if b.abandoned.count > 0 {
            section(&out, "firstrun.export.abandoned")
            out.append(String(localized: FirstRunText.string("firstrun.export.abandonedCount \(Int(b.abandoned.count))")))
            for p in b.abandoned.sample { out.append("- `\(p)`") }
            out.append("")
        }
        if !b.entryPoints.isEmpty {
            section(&out, "firstrun.export.entryPoints")
            for p in b.entryPoints { out.append("- `\(p)`") }
            out.append("")
        }
        if !b.notes.isEmpty {
            section(&out, "firstrun.export.notes")
            for n in b.notes { out.append("- \(n)") }
            out.append("")
        }
        return out.joined(separator: "\n")
    }

    private static func section(_ out: inout [String], _ key: String.LocalizationValue) {
        out.append("## " + FirstRunText.plain(key))
        out.append("")
    }

    private static func lines(_ out: inout [String], _ key: String.LocalizationValue, _ items: [RepoBriefingLine]) {
        guard !items.isEmpty else { return }
        section(&out, key)
        for l in items { out.append("- **\(l.title)**: \(l.detail)") }
        out.append("")
    }
}
