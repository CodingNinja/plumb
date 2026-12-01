import Foundation
import Observation
import PlumbClient

/// "Check Plumb's Guesses" (design/ideas.ai-curator.md section 2): the AI's suggestions for one repository, grouped
/// by system and kind, one selected at a time, as a Mail-style list and detail.
///
/// Nothing changes until the person accepts: loading only reads. Accept, Not This and Accept All each send one
/// decision step to plumbd and keep its receipt, so one Undo reverses exactly that step (a bulk accept included).
@MainActor
@Observable
final class CuratorModel {
    enum Phase: Equatable {
        case loading
        /// The running Plumb service can't list the AI's suggestions (an older one).
        case unavailable
        case failed(ShellError)
        /// Nothing to check: no suggestions, and the AI isn't still looking at any.
        case empty
        case ready
    }

    /// One group of the list: the suggestions about one system, of one kind.
    struct Group: Identifiable, Hashable {
        var system: CuratorRef
        var kind: String
        var items: [CuratorSuggestion]
        var id: String { system.id + "\u{1F}" + kind }

        /// What Accept All would do: the suggestions it takes, and the ones it leaves for the person.
        var bulkPlan: BulkPlan {
            BulkPlan(
                accepting: items.filter(\.acceptableInBulk).map(\.id),
                notSure: items.count { !$0.hasAnswer },
                removing: items.count { $0.hasAnswer && $0.removes }
            )
        }
    }

    struct BulkPlan: Equatable {
        var accepting: [String]
        /// Left alone: the AI isn't sure (or quoted nothing), so there is no answer to accept.
        var notSure: Int
        /// Left alone: they would take something away, so each needs its own look.
        var removing: Int
    }

    /// What the person decided this session, shown as the counts in the header.
    enum Outcome: Equatable {
        case accepted
        case edited
        case notThis
    }

    /// One step that Undo reverses.
    struct Step: Equatable {
        var receipt: String
        var ids: [String]
        var bulk: Bool
        var outcome: Outcome
    }

    private(set) var phase: Phase = .loading
    /// Every suggestion loaded, decided or not, in list order.
    private(set) var all: [CuratorSuggestion] = []
    private(set) var outcomes: [String: Outcome] = [:]
    /// Guesses the AI is still looking at.
    private(set) var waiting = 0
    private(set) var selected: String?
    /// A decision or undo is on its way to plumbd; the buttons wait for it.
    private(set) var working = false
    /// The last decision that failed, in plain words, beside the buttons.
    var actionError: ShellError?
    private(set) var steps: [Step] = []
    /// Document rewrites waiting to be proposed, and how many the last Fix Everything proposed (BulkFix.swift).
    var rewritesPending = 0
    var proposedRewrites = 0

    let repoID: String
    let backend: (any CuratorBackend)?
    let metas: WriteMetaFactory
    /// The window's undo manager (the view hands it over), so Edit › Undo and ⌘Z reverse the last step.
    @ObservationIgnored weak var undoManager: UndoManager?

    init(repoID: String, backend: Any, metas: WriteMetaFactory = WriteMetaFactory()) {
        self.repoID = repoID
        self.backend = backend as? any CuratorBackend
        self.metas = metas
    }

    // MARK: Loading

    func load() async {
        guard let backend else { phase = .unavailable; return }
        if all.isEmpty { phase = .loading }
        do {
            let result = try await backend.curatorSuggestions(CuratorSuggestionsParams(repoID: repoID))
            all = Self.ordered(result.suggestions)
            waiting = max(0, result.waiting)
            outcomes = outcomes.filter { id, _ in all.contains { $0.id == id } }
            phase = all.isEmpty && waiting == 0 ? .empty : .ready
            if selected == nil || !pending.contains(where: { $0.id == selected }) { selected = pending.first?.id }
        } catch is CancellationError {
            return
        } catch let error as ShellError {
            phase = error.isMethodNotFound ? .unavailable : .failed(error)
        } catch {
            phase = .failed(ShellError(client: error))
        }
    }

    /// Systems by name, then kinds in the order people meet them, then subjects by name.
    static func ordered(_ list: [CuratorSuggestion]) -> [CuratorSuggestion] {
        list.sorted {
            let a = ($0.system.label.localizedLowercase, CuratorText.kindRank($0.kind), $0.subject.label.localizedLowercase, $0.id)
            let b = ($1.system.label.localizedLowercase, CuratorText.kindRank($1.kind), $1.subject.label.localizedLowercase, $1.id)
            return a < b
        }
    }

    // MARK: The list

    /// The suggestions still to check, in list order.
    var pending: [CuratorSuggestion] { all.filter { outcomes[$0.id] == nil } }

    var groups: [Group] {
        var out: [Group] = []
        for s in pending {
            if let last = out.indices.last, out[last].system.id == s.system.id, out[last].kind == s.kind {
                out[last].items.append(s)
            } else {
                out.append(Group(system: s.system, kind: s.kind, items: [s]))
            }
        }
        return out
    }

    var selectedSuggestion: CuratorSuggestion? { pending.first { $0.id == selected } }

    func select(_ id: String?) {
        guard let id, pending.contains(where: { $0.id == id }) else { return }
        selected = id
        actionError = nil
    }

    var count: (accepted: Int, notThis: Int) {
        (outcomes.values.count { $0 != .notThis }, outcomes.values.count { $0 == .notThis })
    }

    /// Everything loaded has been decided this session (the list is empty because the person finished).
    var allChecked: Bool { phase == .ready && pending.isEmpty && !all.isEmpty }

    // MARK: Decisions (nothing changes until one of these)

    var canDecide: Bool { !working && selectedSuggestion != nil }
    var canAccept: Bool { canDecide && (selectedSuggestion?.hasAnswer ?? false) }

    func accept() async {
        guard canAccept, let s = selectedSuggestion else { return }
        await send([CuratorDecision(suggestionID: s.id, action: .accept)], bulk: false, outcome: .accepted)
    }

    func notThis() async {
        guard canDecide, let s = selectedSuggestion else { return }
        await send([CuratorDecision(suggestionID: s.id, action: .notThis)], bulk: false, outcome: .notThis)
    }

    /// Accept with the person's own answer; `nothing` means "nothing belongs here".
    func acceptEdited(answer: String, nothing: Bool) async {
        guard canDecide, let s = selectedSuggestion else { return }
        let text = answer.trimmingCharacters(in: .whitespacesAndNewlines)
        guard nothing || !text.isEmpty else { return }
        await send([CuratorDecision(suggestionID: s.id, action: .accept, answer: nothing ? CuratorDecision.none : text)], bulk: false, outcome: .edited)
    }

    /// Accept All for one group: only suggestions with an answer that take nothing away; recorded as one bulk step.
    func acceptAll(in groupID: String) async {
        guard !working, let group = groups.first(where: { $0.id == groupID }) else { return }
        let ids = group.bulkPlan.accepting
        guard !ids.isEmpty else { return }
        await send(ids.map { CuratorDecision(suggestionID: $0, action: .accept) }, bulk: true, outcome: .accepted)
    }

    func send(_ decisions: [CuratorDecision], bulk: Bool, outcome: Outcome) async {
        guard let backend else { return }
        working = true
        actionError = nil
        defer { working = false }
        let ids = decisions.map(\.suggestionID)
        do {
            let result = try await backend.curatorDecide(CuratorDecideParams(
                repoID: repoID, decisions: decisions, bulk: bulk, meta: metas.newWrite(repoID: repoID)
            ))
            let next = nextSelection(after: ids)
            for id in ids { outcomes[id] = outcome }
            selected = next
            let step = Step(receipt: result.receipt, ids: ids, bulk: bulk, outcome: outcome)
            steps.append(step)
            registerUndo(step)
        } catch is CancellationError {
            return
        } catch let error as ShellError {
            actionError = error
        } catch {
            actionError = ShellError(client: error)
        }
    }

    /// The suggestion after the decided ones, as Mail moves to the next message; the one before when they were last.
    private func nextSelection(after ids: [String]) -> String? {
        let list = pending
        guard let first = list.firstIndex(where: { ids.contains($0.id) }) else { return selected }
        let rest = list.filter { !ids.contains($0.id) }
        if let after = list[first...].first(where: { !ids.contains($0.id) }) { return after.id }
        return rest.last?.id
    }

    // MARK: Undo

    var canUndo: Bool { !working && !steps.isEmpty }

    /// Reverses the last step: its corrections leave `.plumb/curation.json` and its cards come back, selected.
    func undo() async {
        guard let backend, !working, let step = steps.last else { return }
        working = true
        actionError = nil
        defer { working = false }
        do {
            try await backend.curatorUndo(CuratorUndoParams(repoID: repoID, receipt: step.receipt, meta: metas.newWrite(repoID: repoID)))
            steps.removeLast()
            for id in step.ids { outcomes[id] = nil }
            selected = step.ids.first
        } catch is CancellationError {
            return
        } catch let error as ShellError {
            actionError = error
        } catch {
            actionError = ShellError(client: error)
        }
    }

    private func registerUndo(_ step: Step) {
        guard let undoManager else { return }
        undoManager.registerUndo(withTarget: self) { model in
            Task { @MainActor in await model.undo() }
        }
        undoManager.setActionName(CuratorText.undoName(step))
    }
}
