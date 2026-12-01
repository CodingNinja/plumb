import PlumbClient

/// What happened to a section between two versions.
enum SectionMark { case added, removed, changed }

struct SectionRow: Identifiable, Equatable {
    let mark: SectionMark
    let name: String
    var id: String { "\(mark):\(name)" }
}

/// One row of the side-by-side view: the old line and the new line that replaced it (either may be missing).
struct SideRow: Identifiable {
    let id: Int
    let old: LineChange?
    let new: LineChange?
}

enum VersionCompareRows {
    /// Sections in plain terms: headings added or removed in the lines, plus the sections the report says changed.
    static func sections(report: ChangeReport?, lines: [LineChange]) -> [SectionRow] {
        var rows: [SectionRow] = []
        var seen = Set<String>()
        func add(_ mark: SectionMark, _ name: String) {
            let key = "\(mark):\(name)"
            if seen.insert(key).inserted { rows.append(SectionRow(mark: mark, name: name)) }
        }
        var added: [String] = [], removed: [String] = []
        for line in lines {
            guard let title = heading(line.text) else { continue }
            if line.kind == .added { added.append(title) } else if line.kind == .removed { removed.append(title) }
        }
        for name in added where !removed.contains(name) { add(.added, name) }
        for name in removed where !added.contains(name) { add(.removed, name) }
        var changedNames: [String] = []
        for claim in report?.facts.claimChanges ?? [] { if let s = claim.section { changedNames.append(s) } }
        for concept in report?.concepts ?? [] { if let s = concept.section { changedNames.append(s) } }
        for name in changedNames where !added.contains(name) && !removed.contains(name) { add(.changed, name) }
        return rows
    }

    private static func heading(_ text: String) -> String? {
        let trimmed = text.drop(while: { $0 == " " })
        guard trimmed.hasPrefix("#") else { return nil }
        let title = trimmed.drop(while: { $0 == "#" }).trimmingCharacters(in: .whitespaces)
        return title.isEmpty ? nil : title
    }

    /// Pairs each run of removed lines with the added lines that follow it, so old and new sit on the same row.
    static func sideBySide(_ lines: [LineChange]) -> [SideRow] {
        var rows: [SideRow] = []
        var removed: [LineChange] = [], added: [LineChange] = []
        func flush() {
            for i in 0..<max(removed.count, added.count) {
                rows.append(SideRow(id: rows.count, old: i < removed.count ? removed[i] : nil, new: i < added.count ? added[i] : nil))
            }
            removed = []; added = []
        }
        for line in lines {
            switch line.kind {
            case .removed:
                if !added.isEmpty { flush() }
                removed.append(line)
            case .added: added.append(line)
            default: flush()
            }
        }
        flush()
        return rows
    }
}
