import Foundation
import PlumbClient

/// Remembers the card data of each NEEDS YOU row between builds of the screen data (b2-39): a card is rebuilt only when
/// something it is made from changed (the row, its layer, the loaded finding detail, the keycaps, the AI switch, the
/// fade), not for all ~800 rows whenever one of them changes.
@MainActor
final class TodayCardMemo {
    private struct Key: Equatable {
        var row: TodayRow
        var layer: TriageLayer
        var detail: FindingDetail?
        var showsKeycaps: Bool
        var hypothesesVisible: Bool
        var resolving: Bool
        /// The profile's words: a card's strings (action names, tooltips, spoken text) are rebuilt when it changes.
        var register: WordRegister
    }

    private struct Stored {
        var key: Key
        var card: TodayCardData
        /// The row's strings (b2-44), built with the card so the row's body does no lookups.
        var texts: TodayRowTexts
    }

    private var stored: [String: Stored] = [:]
    private var next: [String: Stored] = [:]

    private var register: WordRegister = .technical
    private var keycapsEnabled = false
    private var focusedID: String?

    /// The gate and the focused card are read once per build, not once per row (each read scans the queue).
    func begin(triage: TriageController) {
        next = [:]
        focusedID = triage.focusedItemID
        keycapsEnabled = triage.gate.isEnabled
        register = PageNames.currentRegister
    }

    /// Drops the cards of rows that left the list.
    func end() { stored = next }

    func card(for row: TodayRow, triage: TriageController, hypothesesVisible: Bool, resolving: Set<String>) -> TodayCardData {
        built(for: row, triage: triage, hypothesesVisible: hypothesesVisible, resolving: resolving).card
    }

    /// The card with the strings of its row, rebuilt only when the card is.
    func built(for row: TodayRow, triage: TriageController, hypothesesVisible: Bool, resolving: Set<String>) -> (card: TodayCardData, texts: TodayRowTexts) {
        let key = Key(
            row: row,
            layer: triage.layer(of: row.id),
            detail: row.item.findingID.flatMap { triage.details[$0] },
            showsKeycaps: row.id == focusedID && keycapsEnabled,
            hypothesesVisible: hypothesesVisible,
            resolving: resolving.contains(row.id),
            register: register
        )
        if let hit = next[row.id] ?? stored[row.id], hit.key == key {
            next[row.id] = hit
            return (hit.card, hit.texts)
        }
        let card = triage.cardData(for: row)
        let texts = TodayRowTexts(row: card.row, actor: row.item.actor?.name, suggestion: card.suggestion, actions: card.actions, register: register)
        next[row.id] = Stored(key: key, card: card, texts: texts)
        return (card, texts)
    }
}

/// Everything the Today screen of one window and repository keeps between visits (b2-39): the model (started once), the
/// triage controller, the built screen data and the card memo. Navigating away and back builds nothing new when nothing
/// changed.
@MainActor
final class TodaySession {
    let model: TodayModel
    let triage: TriageController
    let cache = TodayDataCache()
    let cards = TodayCardMemo()

    /// The agents' proposals waiting for review in this repository (m89-06); nil for All repositories.
    let proposals: ProposalReviewModel?

    init(model: TodayModel, environment: ShellEnvironment) {
        self.model = model
        proposals = model.repoID.map { ProposalReviewModel(repoID: $0, backend: environment.backend) }
        triage = TriageController(
            model: model,
            environment: environment,
            accessibility: .system(launchOptions: environment.launchOptions)
        )
    }
}

/// One window's Today session: made on the first visit to Today and kept until the repository changes or the window
/// goes (the model then stops, and its own deinit cancels what is left).
@MainActor
final class TodaySessionStore {
    private var current: (repoID: String?, session: TodaySession)?

    func session(repoID: String?, environment: ShellEnvironment) -> TodaySession {
        if let current, current.repoID == repoID { return current.session }
        current?.session.model.stop()
        let session = TodaySession(model: TodayModel(repoID: repoID, environment: environment), environment: environment)
        current = (repoID, session)
        return session
    }

    isolated deinit {
        current?.session.model.stop()
    }
}
