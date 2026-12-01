import PlumbClient
import PlumbDesign
import SwiftUI

/// dp-03: the one honest line under a decision's title ("Is it still true?"): a symbol, a sentence and counts that jump
/// to the parts that explain them. A tick appears only when everything checkable was checked and nothing is open; an
/// unchecked result never gets a reassuring word.
struct DecisionVerdict {
    struct Link {
        let title: String
        let help: String
        let anchor: DecisionAnchor
    }

    let symbol: String
    let tint: Color
    let sentence: String
    let help: String
    let links: [Link]

    static func make(row: DecisionRow, result: DecisionsGetResult?, watches: [DecisionWatch]?) -> DecisionVerdict {
        let w = KnowledgeText.w
        let health = DecisionHealthLine.make(row)
        // Not an accepted decision in force: the health line already says it (replaced, not agreed yet, not confirmed).
        switch health.kind {
        case .replaced, .notConfirmed, .notInUse:
            return DecisionVerdict(symbol: health.symbol, tint: Color.ds.labelSecondary, sentence: health.text + ".", help: health.help, links: [])
        default: break
        }
        guard let result else {
            // Still reading the details: say so, never a result we do not have.
            return DecisionVerdict(
                symbol: "circle.dashed", tint: Color.ds.labelTertiary,
                sentence: w("decision.verdict.reading", "Checking what this decision rests on\u{2026}"), help: health.help, links: [])
        }
        let questions = result.assumptions.filter { $0.kind == "open_question" }.count
        let assumptions = result.assumptions.filter { $0.kind != "open_question" }
        let byPerson = assumptions.filter { $0.state == "unknown" }.count
        let changedAssumptions = assumptions.filter { $0.state == "changed" }.count
        let live = (watches ?? result.watches).filter(\.on)
        let hits = live.reduce(0) { $0 + Int($1.hitCount) }
        let changed = hits > 0 || changedAssumptions > 0 || health.kind == .changed
        let checked = !live.isEmpty || assumptions.contains { $0.state == "holds" }

        var sentences: [String] = []
        if changed {
            sentences.append(w("decision.verdict.changed", "Something this decision rests on has changed. Review it to see whether the decision still stands."))
        } else if checked {
            sentences.append(w("decision.verdict.unchanged", "Nothing Plumb watches has changed."))
        } else {
            sentences.append(w("decision.verdict.nothing", "Plumb isn\u{2019}t checking anything for this decision yet."))
        }
        if questions > 0 { sentences.append(count(questions, one: "question is", many: "questions are", tail: "still open.")) }
        if byPerson > 0 {
            sentences.append(count(byPerson, one: "assumption", many: "assumptions", tail: byPerson == 1 ? "can only be checked by a person." : "can only be checked by people."))
        }
        let holds = !changed && checked && questions == 0 && byPerson == 0 && health.kind == .holds
        var sentence = sentences.joined(separator: " ")
        if holds { sentence = w("decision.verdict.holds", "Still holds.") + " " + sentence }

        var links: [Link] = []
        if !assumptions.isEmpty {
            links.append(Link(
                title: count(assumptions.count, one: "assumption", many: "assumptions", tail: nil),
                help: w("decision.verdict.rests.help", "Go to what this decision rests on."), anchor: .rests))
        }
        if questions > 0 {
            links.append(Link(
                title: count(questions, one: "open question", many: "open questions", tail: nil),
                help: w("decision.verdict.open.help", "Go to the questions still open."), anchor: .open))
        }
        links.append(Link(
            title: count(live.count, one: "watch", many: "watches", tail: nil),
            help: w("decision.verdict.watches.help", "Go to what Plumb watches for this decision."), anchor: .watches))

        let symbol: String
        let tint: Color
        if changed { (symbol, tint) = ("exclamationmark.circle", Color.ds.signalWatch) }
        else if holds { (symbol, tint) = ("checkmark.circle", Color.ds.signalOk) }
        else { (symbol, tint) = ("questionmark.circle", Color.ds.labelSecondary) }
        let help = (changed || holds) ? health.help
            : w("decision.verdict.partial.help", "Plumb can\u{2019}t say for certain that this still holds: some of what it rests on can\u{2019}t be checked by Plumb, or is still open. Look at the parts below.")
        return DecisionVerdict(symbol: symbol, tint: tint, sentence: sentence, help: help, links: links)
    }

    private static func count(_ n: Int, one: String, many: String, tail: String?) -> String {
        [String(n), n == 1 ? one : many, tail].compactMap { $0 }.joined(separator: " ")
    }
}
