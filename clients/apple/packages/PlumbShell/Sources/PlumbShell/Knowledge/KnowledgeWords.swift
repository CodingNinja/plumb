import Foundation
import PlumbClient
import PlumbDesign

/// The plain-language words of the designed Systems, Decisions and Ideas screens (design/copy/finding-cards.md): what a
/// status, a source or a member reason means, in words a person who has never seen Plumb understands. Every word is a
/// `Knowledge.xcstrings` entry (KNW-02; the English here is only the fallback of a catalog that was not compiled). A
/// value this build does not know is shown as sent (S53), never hidden.
extension KnowledgeText {
    /// The catalog's text for `key`, `english` when the catalog has none.
    static func w(_ key: String, _ english: String) -> String {
        Bundle.module.localizedString(forKey: key, value: english, table: ShellText.knowledgeTable)
    }

    /// The catalog's text for `key`, or for `plainKey` in the plain register (a reader's wording: "project area" for
    /// "system", "AI assistant" for "AI agent"). The register is the profile's now, as for every string built when asked.
    static func wp(
        _ key: String, _ english: String, plain plainKey: String, _ plainEnglish: String,
        register: WordRegister = PageNames.currentRegister
    ) -> String {
        register == .plain ? w(plainKey, plainEnglish) : w(key, english)
    }

    // MARK: Decisions

    static func decisionStatus(_ raw: String) -> String {
        switch raw {
        case "proposed": w("word.decision.proposed", "Proposed")
        case "accepted": w("word.decision.accepted", "Accepted")
        case "rejected": w("word.decision.rejected", "Rejected")
        case "deferred": w("word.decision.deferred", "Deferred")
        case "superseded": w("word.decision.superseded", "Replaced")
        case "reverted": w("word.decision.reverted", "Reversed")
        case "unknown": w("word.decision.unknown", "Status not stated")
        default: words(raw)
        }
    }

    /// The tooltip of a decision's status.
    static func decisionStatusHelp(_ raw: String) -> String {
        switch raw {
        case "proposed": w("word.decision.proposed.help", "Suggested, not yet agreed.")
        case "accepted": w("word.decision.accepted.help", "Agreed. This is what the project does.")
        case "rejected": w("word.decision.rejected.help", "Considered and turned down.")
        case "deferred": w("word.decision.deferred.help", "Put off for later.")
        case "superseded": w("word.decision.superseded.help", "A later decision took its place.")
        case "reverted": w("word.decision.reverted.help", "It was made and then undone.")
        case "unknown": w("word.decision.unknown.help", "The source does not say whether it was agreed.")
        default: ""
        }
    }

    /// Where a decision was found. `ai_extracted` names AI only because an AI pass really produced it (KNW-03).
    static func decisionSource(_ raw: String) -> String {
        switch raw {
        case "adr": w("word.source.adr", "Decision record")
        case "doc_section": w("word.source.docSection", "Section of a document")
        case "commit_trailer": w("word.source.commitTrailer", "Commit message")
        case "commit_pattern": w("word.source.commitPattern", "Commit message (guessed from its wording)")
        case "code_comment": w("word.source.codeComment", "Code comment")
        case "agent": wp("word.source.agent", "Registered by an AI agent", plain: "word.plain.source.agent", "Registered by an AI assistant")
        case "ai_extracted": w("word.source.aiExtracted", "Suggested by on-device AI")
        default: w("word.source.automatic", "Found automatically")
        }
    }

    static func optionOutcome(_ raw: String) -> String {
        switch raw {
        case "chosen": w("word.option.chosen", "Chosen")
        case "rejected": w("word.option.rejected", "Rejected")
        case "deferred": w("word.option.deferred", "Deferred")
        case "considered": w("word.option.considered", "Considered")
        default: words(raw)
        }
    }

    static func assumptionState(_ raw: String) -> String {
        switch raw {
        case "holds": w("word.assumption.holds", "Still holds")
        case "changed": w("word.assumption.changed", "May have changed")
        case "unknown": w("word.assumption.unknown", "Not checked")
        default: words(raw)
        }
    }

    // MARK: Ideas

    /// What found an idea, in words: `rule:madr-options@1` is "Options of a decision record"; a rule this build does
    /// not name is "Found automatically", never its engine id (KNW-03).
    static func ideaSource(_ raw: String) -> String {
        var name = raw
        if let at = name.firstIndex(of: "@") { name = String(name[..<at]) }
        switch name {
        case "rule:madr-options": return w("word.ideaSource.madrOptions", "Options of a decision record")
        case "rule:alternatives-section": return w("word.ideaSource.alternatives", "Alternatives section of a document")
        case "rule:todo-comment": return w("word.ideaSource.todo", "TODO comment in code")
        case "agent": return wp("word.source.agent", "Registered by an AI agent", plain: "word.plain.source.agent", "Registered by an AI assistant")
        default: return name.hasPrefix("ai:") ? w("word.source.aiExtracted", "Suggested by on-device AI") : w("word.source.automatic", "Found automatically")
        }
    }

    static func ideaStatus(_ raw: String) -> String {
        switch raw {
        case "proposed": w("word.idea.proposed", "Proposed")
        case "exploring": w("word.idea.exploring", "Being explored")
        case "deferred": w("word.idea.deferred", "Deferred")
        case "rejected": w("word.idea.rejected", "Rejected")
        case "abandoned": w("word.idea.abandoned", "Abandoned")
        case "open_question": w("word.idea.openQuestion", "Open question")
        case "implemented": w("word.idea.implemented", "Implemented")
        default: words(raw)
        }
    }

    /// The heading of a group of ideas with that status.
    static func ideaGroupTitle(_ raw: String) -> String {
        raw == "open_question" ? w("word.idea.openQuestions", "Open questions") : ideaStatus(raw)
    }

    static func ideaStatusHelp(_ raw: String) -> String {
        switch raw {
        case "proposed": w("word.idea.proposed.help", "Suggested, not yet tried.")
        case "exploring": w("word.idea.exploring.help", "Someone is looking into it.")
        case "deferred": w("word.idea.deferred.help", "Set aside for now. The note says when to look again.")
        case "rejected": w("word.idea.rejected.help", "Considered and turned down.")
        case "abandoned": w("word.idea.abandoned.help", "Nobody has touched it for a long time.")
        case "open_question": w("word.idea.openQuestion.help", "A question the documents raise and nobody has answered.")
        case "implemented": w("word.idea.implemented.help", "It was built.")
        default: ""
        }
    }

    // MARK: Systems

    static func systemStatus(_ raw: String) -> String {
        switch raw {
        case "implemented": w("word.system.implemented", "In the code")
        case "planned": w("word.system.planned", "Planned, no code yet")
        case "removed": w("word.system.removed", "Removed from the code")
        default: words(raw)
        }
    }

    /// The status in a table cell: one word.
    static func systemStatusShort(_ raw: String) -> String {
        switch raw {
        case "implemented": w("word.system.implemented.short", "Built")
        case "planned": w("word.system.planned.short", "Planned")
        case "removed": w("word.system.removed.short", "Removed")
        default: words(raw)
        }
    }

    static func systemStatusHelp(_ raw: String) -> String {
        switch raw {
        case "implemented": wp("word.system.implemented.help", "Source files for this system exist.", plain: "word.plain.system.implemented.help", "Source files for this project area exist.")
        case "planned": w("word.system.planned.help", "Only plans or proposals mention it so far.")
        case "removed": w("word.system.removed.help", "Its code was deleted, but documents still describe it.")
        default: ""
        }
    }

    static func systemKind(_ raw: String) -> String {
        switch raw {
        case "module": w("word.system.kind.module", "Module")
        case "directory": w("word.system.kind.directory", "Folder")
        case "other": w("word.system.kind.other", "Other")
        default: words(raw)
        }
    }

    static func coverage(_ raw: String) -> String {
        switch raw {
        case "documented": w("word.coverage.documented", "Well documented")
        case "thin": w("word.coverage.thin", "Thinly documented")
        case "missing": w("word.coverage.missing", "No documents")
        default: words(raw)
        }
    }

    static func coverageHelp(_ raw: String) -> String {
        switch raw {
        case "documented": wp("word.coverage.documented.help", "Documents that are up to date describe this system directly.", plain: "word.plain.coverage.documented.help", "Documents that are up to date describe this project area directly.")
        case "thin": wp("word.coverage.thin.help", "Few documents describe this system, or they look out of date.", plain: "word.plain.coverage.thin.help", "Few documents describe this project area, or they look out of date.")
        case "missing": wp("word.coverage.missing.help", "No document describes this system.", plain: "word.plain.coverage.missing.help", "No document describes this project area.")
        default: ""
        }
    }

    /// A system's freshness in the shared health words (components/HealthWords): "Up to date", "May be out of date",
    /// "Needs a look", "Not checked yet"; never "Drifting" or "Stale".
    static func freshness(_ raw: String) -> String {
        if let band = DSFreshnessBand(rawValue: raw) { return String(localized: HealthWords.phrase(freshness: band).title) }
        return raw.isEmpty ? String(localized: HealthPhrase.notCheckedYet.title) : words(raw)
    }

    static func freshnessHelp(_ raw: String) -> String {
        switch raw {
        case "fresh": w("word.freshness.fresh.help", "Its source of truth kept up with the code it describes.")
        case "drifting": w("word.freshness.drifting.help", "The code changed since its source of truth was last updated or checked.")
        case "stale": w("word.freshness.stale.help", "The code moved on a lot since its source of truth was last updated or checked. Someone should look.")
        case "unknown": w("word.freshness.unknown.help", "Its documents name nothing Plumb can check against the code.")
        case "exempt": w("word.freshness.exempt.help", "Historical or superseded documents are not scored.")
        default: ""
        }
    }

    static func sourceState(_ raw: String?) -> String {
        switch raw {
        case "verified": w("word.source.state.verified", "Verified by a person")
        case "inferred": w("word.source.state.inferred", "Ranked highest by Plumb")
        case "competing": w("word.source.state.competing", "Documents compete to be the source of truth")
        default: w("word.source.state.none", "No clear source of truth")
        }
    }

    static func claimState(_ raw: String) -> String {
        switch raw {
        case "drifted": w("word.claim.drifted", "The code it points at changed")
        case "contradicted": w("word.claim.contradicted", "The code says otherwise")
        default: words(raw)
        }
    }

    /// How close a document is to its system.
    static func tier(_ raw: String) -> String {
        switch raw {
        case "direct": w("word.tier.direct", "Points straight at it")
        case "structural": w("word.tier.structural", "Shares its structure")
        default: w("word.tier.related", "Related")
        }
    }

    static func intentFamily(_ raw: String) -> String {
        switch raw {
        case "architecture": w("word.family.architecture", "Architecture")
        case "specification": w("word.family.specification", "Specifications")
        case "guide": w("word.family.guide", "Guides")
        case "decision": w("word.family.decision", "Decision records")
        case "plan": w("word.family.plan", "Plans and proposals")
        case "investigation": w("word.family.investigation", "Investigations and notes")
        case "agent": wp("word.family.agent", "Agent instructions", plain: "word.plain.family.agent", "Instructions for AI assistants")
        default: w("word.family.other", "Other documents")
        }
    }

    static func systemSort(_ key: SystemsViewState.SortKey, register: WordRegister = PageNames.currentRegister) -> String {
        switch key {
        case .attention: w("word.sort.attention", "Needs a Look First")
        case .name: w("word.sort.name", "Name")
        case .documents: w("word.sort.documents", "Documents")
        case .code: w("word.sort.code", "Source Files")
        case .freshness: w("word.sort.freshness", "Freshness")
        case .open: register == .plain ? w("word.plain.sort.open", "Most Things to Check") : w("word.sort.open", "Open Findings")
        case .changes: w("word.sort.changes", "Recent Changes")
        case .leastDocumented: w("word.sort.leastDocumented", "Least Documented First")
        }
    }

    /// Where a system's name came from, as a sentence ending.
    static func titleBasis(_ raw: String) -> String {
        switch raw {
        case "manifest": w("word.titleBasis.manifest", "the name in its package file")
        case "path": w("word.titleBasis.path", "its folder name")
        case "heading": w("word.titleBasis.heading", "a heading in a document")
        case "ai_hypothesis": w("word.titleBasis.ai", "a suggestion by on-device AI")
        case "user": w("word.titleBasis.user", "your choice")
        default: words(raw)
        }
    }

    /// Why a document belongs to a system: the engine's reason words (`link, path x2`) as a sentence.
    static func memberReason(_ raw: String) -> String {
        let parts = raw.split(separator: ",").map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty }
        let phrases = parts.map { part -> String in
            let pieces = part.split(separator: " ")
            let name = pieces.first.map(String.init) ?? part
            switch name {
            case "link": return w("word.reason.link", "links to it")
            case "path": return w("word.reason.path", "mentions a path inside it")
            case "symbol": return w("word.reason.symbol", "names something defined in it")
            case "heading": return w("word.reason.heading", "has its name as a heading")
            default: return part
            }
        }
        guard let first = phrases.first else { return "" }
        return (first.prefix(1).uppercased() + first.dropFirst()) + phrases.dropFirst().map { ", " + $0 }.joined()
    }

    /// The one-line summary under a system's name: `Module · src/trim · 7 documents · 15 source files · 4 decisions`.
    static func systemFacts(_ row: SystemRow, result: SystemsGetResult? = nil) -> String {
        var parts = [systemKind(row.kind)]
        if !row.rootPaths.isEmpty { parts.append(row.rootPaths.joined(separator: ", ")) }
        if let docs = row.documents { parts.append(String(localized: ShellText.knowledge("knowledge.count.documents \(docs)"))) }
        parts.append(String(localized: ShellText.knowledge("knowledge.count.sourceFiles \(row.sourceFiles)")))
        if let result {
            let decisions = Int64(result.decisions.count)
            let questions = Int64(result.ideas.count { $0.status == "open_question" })
            if decisions > 0 { parts.append(String(localized: ShellText.knowledge("knowledge.count.decisions \(decisions)"))) }
            if questions > 0 { parts.append(String(localized: ShellText.knowledge("knowledge.count.questions \(questions)"))) }
        }
        return parts.joined(separator: " · ")
    }

    /// `1 line`, `2,380 lines`.
    static func lines(_ n: Int64) -> String {
        String(localized: ShellText.knowledge("knowledge.count.lines \(n)"))
    }
}

// MARK: - b2-29: tripwires, groups, sorts and where ideas come from

extension KnowledgeText {
    /// What a tripwire watches for, in a sentence fragment: `a package "ioredis"`.
    static func tripwireSummary(_ wire: DecisionTripwire) -> String {
        let what: String
        switch wire.kind {
        case "package": what = String(format: w("word.tripwire.package", "the package “%@”"), wire.pattern)
        case "import": what = String(format: w("word.tripwire.import", "the import “%@”"), wire.pattern)
        case "keyword": what = String(format: w("word.tripwire.keyword", "the word “%@”"), wire.pattern)
        case "path_glob": what = String(format: w("word.tripwire.path", "files matching “%@”"), wire.pattern)
        default: what = "“\(wire.pattern)”"
        }
        return String(format: w("word.tripwire.watches", "Watches for %@"), what)
    }

    static func decisionGrouping(_ key: DecisionsViewState.Grouping) -> String {
        switch key {
        case .system: wp("word.groupBy.system", "System", plain: "word.plain.groupBy.system", "Project area")
        case .status: w("word.groupBy.status", "Status")
        case .source: w("word.groupBy.source", "Where it was found")
        case .date: w("word.groupBy.date", "Year decided")
        }
    }

    static func decisionSort(_ key: DecisionsViewState.SortKey) -> String {
        switch key {
        case .newest: w("word.sort.newest", "Newest First")
        case .oldest: w("word.sort.oldest", "Oldest First")
        case .title: w("word.sort.title", "Title")
        case .status: w("word.sort.status", "Status")
        }
    }

    static func ideaGrouping(_ key: IdeasViewState.Grouping) -> String {
        switch key {
        case .status: w("word.groupBy.status", "Status")
        case .system: wp("word.groupBy.system", "System", plain: "word.plain.groupBy.system", "Project area")
        case .source: w("word.groupBy.origin", "Where it came from")
        }
    }

    static func ideaSort(_ key: IdeasViewState.SortKey) -> String {
        switch key {
        case .revisit: w("word.sort.revisit", "Revisit First")
        case .title: w("word.sort.title", "Title")
        }
    }

    /// Where an idea came from, as the filter and the groups name it.
    static func ideaOrigin(_ kind: String) -> String {
        switch kind {
        case "agent": wp("word.source.agent", "Registered by an AI agent", plain: "word.plain.source.agent", "Registered by an AI assistant")
        case "ai": w("word.source.aiExtracted", "Suggested by on-device AI")
        default: w("word.source.automatic", "Found automatically")
        }
    }
}

