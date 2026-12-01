import Foundation
import PlumbClient

/// Plain words of "Check Plumb's Guesses". Every string lives in `Curator.xcstrings`.
enum CuratorText {
    static let table = "Curator"

    static func string(_ key: String.LocalizationValue) -> String {
        String(localized: ShellText.resource(key, table: table))
    }

    static func resource(_ key: String.LocalizationValue) -> LocalizedStringResource {
        ShellText.resource(key, table: table)
    }

    static var title: String { string("curator.title") }
    static var intro: String { string("curator.intro") }
    static var introHelp: String { string("curator.intro.help") }
    static var close: String { string("curator.close") }
    static var closeHelp: String { string("curator.close.help") }

    // MARK: States
    static var loading: String { string("curator.loading") }
    static var unavailableTitle: String { string("curator.unavailable.title") }
    static var unavailableBody: String { string("curator.unavailable.body") }
    static var emptyTitle: String { string("curator.empty.title") }
    static var emptyBody: String { string("curator.empty.body") }
    static var doneTitle: String { string("curator.done.title") }
    static var doneBody: String { string("curator.done.body") }
    static func waiting(_ n: Int) -> String { string("curator.waiting \(n)") }
    static var waitingHelp: String { string("curator.waiting.help") }
    static var noSelection: String { string("curator.noSelection") }

    // MARK: Header counts
    static func toCheck(_ n: Int) -> String { string("curator.toCheck \(n)") }
    static func accepted(_ n: Int) -> String { string("curator.accepted \(n)") }
    static func notThisCount(_ n: Int) -> String { string("curator.notThisCount \(n)") }
    static var countsHelp: String { string("curator.counts.help") }

    // MARK: Groups
    static func groupTitle(_ g: CuratorModel.Group) -> String { string("curator.group \(g.system.label) \(kindName(g.kind))") }
    static var acceptAll: String { string("curator.acceptAll") }
    static var acceptAllHelp: String { string("curator.acceptAll.help") }
    static var acceptAllNoneHelp: String { string("curator.acceptAll.none.help") }
    static func acceptAllQuestion(_ n: Int, system: String) -> String { string("curator.acceptAll.question \(n) \(system)") }
    static func acceptAllMessage(_ plan: CuratorModel.BulkPlan) -> String {
        var parts = [string("curator.acceptAll.message \(plan.accepting.count)")]
        if plan.notSure > 0 { parts.append(string("curator.acceptAll.leavesNotSure \(plan.notSure)")) }
        if plan.removing > 0 { parts.append(string("curator.acceptAll.leavesRemoving \(plan.removing)")) }
        parts.append(string("curator.acceptAll.undo"))
        return parts.joined(separator: " ")
    }
    static func acceptAllConfirm(_ n: Int) -> String { string("curator.acceptAll.confirm \(n)") }
    static var cancel: String { string("curator.cancel") }

    // MARK: Rows
    static var rowNotSure: String { string("curator.row.notSure") }
    static var rowRemoves: String { string("curator.row.removes") }

    // MARK: The card
    static var showsNow: String { string("curator.card.showsNow") }
    static var showsNowHelp: String { string("curator.card.showsNow.help") }
    static var aiSuggests: String { string("curator.card.aiSuggests") }
    static var aiSuggestsHelp: String { string("curator.card.aiSuggests.help") }
    static var why: String { string("curator.card.why") }
    static var evidence: String { string("curator.card.evidence") }
    static var evidenceHelp: String { string("curator.card.evidence.help") }
    static var noEvidence: String { string("curator.card.noEvidence") }
    static var removesTitle: String { string("curator.card.removes") }
    static var removesHelp: String { string("curator.card.removes.help") }

    /// The AI's answer in a sentence.
    static func suggestion(_ s: CuratorSuggestion) -> String {
        switch s.verdict {
        case .change:
            if let t = s.target { return string("curator.verdict.change \(t.label)") }
            return string("curator.verdict.nothing")
        case .confirm:
            return string("curator.verdict.confirm \((s.guess ?? s.target)?.label ?? s.subject.label)")
        case .notSure:
            return string("curator.verdict.notSure")
        }
    }

    /// How sure the AI is, in words; the percent goes in the tooltip.
    static func sureness(_ confidence: Double) -> String {
        switch confidence {
        case 0.9...: string("curator.sure.very")
        case 0.7..<0.9: string("curator.sure.fairly")
        case 0.5..<0.7: string("curator.sure.somewhat")
        default: string("curator.sure.not")
        }
    }

    static func surenessHelp(_ confidence: Double) -> String {
        string("curator.sure.help \(Int((min(max(confidence, 0), 1) * 100).rounded()))")
    }

    static func madeBy(_ s: CuratorSuggestion) -> String {
        if s.onDevice { return string("curator.madeBy.onDevice") }
        if let p = s.provider, !p.isEmpty { return string("curator.madeBy.provider \(p)") }
        return string("curator.madeBy.other")
    }

    static var madeByHelp: String { string("curator.madeBy.help") }

    /// Where a quote comes from, readable: "src/a.go, line 12" for a file, "section 3" in a document.
    static func place(_ ref: String) -> String {
        var path = ref
        var anchor: Substring?
        if let hash = ref.lastIndex(of: "#") {
            path = String(ref[..<hash])
            anchor = ref[ref.index(after: hash)...]
        }
        var where_: String?
        if path.hasPrefix("file:") {
            where_ = String(path.dropFirst(5))
        } else if path.hasPrefix("doc:") {
            where_ = nil
        } else {
            where_ = path
        }
        let line = anchor.flatMap { a in a.first == "L" ? Int(a.dropFirst()) : nil }
        let section = anchor.flatMap { a in a.first == "S" ? Int(a.dropFirst()) : nil }
        switch (where_, line, section) {
        case let (w?, l?, _): return string("curator.place.line \(w) \(l)")
        case let (w?, _, s?): return string("curator.place.section \(w) \(s)")
        case let (w?, nil, nil): return w
        case let (nil, _, s?): return string("curator.place.docSection \(s)")
        default: return string("curator.place.doc")
        }
    }

    // MARK: Buttons
    static var accept: String { string("curator.accept") }
    static var acceptHelp: String { string("curator.accept.help") }
    static var acceptNoAnswerHelp: String { string("curator.accept.noAnswer.help") }
    static var acceptRemovesHelp: String { string("curator.accept.removes.help") }
    static var notThis: String { string("curator.notThis") }
    static var notThisHelp: String { string("curator.notThis.help") }
    static var edit: String { string("curator.edit") }
    static var editHelp: String { string("curator.edit.help") }
    static var working: String { string("curator.working") }
    static func failed(_ error: ShellError) -> LocalizedStringResource { error.copy }

    // MARK: Edit sheet
    static var editTitle: String { string("curator.editSheet.title") }
    static func editPrompt(_ s: CuratorSuggestion) -> String { string("curator.editSheet.prompt \(kindName(s.kind)) \(s.subject.label)") }
    static var editField: String { string("curator.editSheet.field") }
    static var editNothing: String { string("curator.editSheet.nothing") }
    static var editNothingHelp: String { string("curator.editSheet.nothing.help") }
    static var editSave: String { string("curator.editSheet.save") }
    static var editSaveHelp: String { string("curator.editSheet.save.help") }

    // MARK: Undo
    static func undoName(_ step: CuratorModel.Step) -> String {
        if step.bulk { return string("curator.undo.bulk \(step.ids.count)") }
        switch step.outcome {
        case .accepted, .edited: return string("curator.undo.accept")
        case .notThis: return string("curator.undo.notThis")
        }
    }

    // MARK: Kinds (attribution kinds, backend/internal/core/attribution/bars.go). Open: unknown kinds read generically.

    /// The kinds this build has words for, in the order people meet them.
    static let knownKinds = [
        "system.summary", "system.source_of_truth", "doc.system", "code.system", "doc.kind", "doc.competing",
        "doc.status", "doc.change", "claim.target", "finding.subject", "knowledge.owner",
    ]

    static func kindRank(_ kind: String) -> Int { knownKinds.firstIndex(of: kind) ?? knownKinds.count }

    static func kindName(_ kind: String) -> String {
        switch kind {
        case "system.summary": string("curator.kind.system.summary")
        case "system.source_of_truth": string("curator.kind.system.source_of_truth")
        case "doc.system": string("curator.kind.doc.system")
        case "code.system": string("curator.kind.code.system")
        case "doc.kind": string("curator.kind.doc.kind")
        case "doc.competing": string("curator.kind.doc.competing")
        case "doc.status": string("curator.kind.doc.status")
        case "doc.change": string("curator.kind.doc.change")
        case "claim.target": string("curator.kind.claim.target")
        case "finding.subject": string("curator.kind.finding.subject")
        case "knowledge.owner": string("curator.kind.knowledge.owner")
        default: string("curator.kind.other")
        }
    }
}
