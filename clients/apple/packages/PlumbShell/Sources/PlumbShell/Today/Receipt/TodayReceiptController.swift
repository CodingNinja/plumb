import Foundation
import Observation
import PlumbClient
import SwiftUI

/// The three things a receipt card does. Each has a key so it works without a pointer.
enum TodayReceiptAction: CaseIterable, Hashable {
    case openAgents, copySummary, acknowledge

    var title: String {
        switch self {
        case .openAgents: TodayReceiptWords.string("receipt.action.open")
        case .copySummary: TodayReceiptWords.string("receipt.action.copy")
        case .acknowledge: TodayReceiptWords.string("receipt.action.ack")
        }
    }

    var help: String {
        switch self {
        case .openAgents: TodayReceiptWords.string("receipt.action.open.help")
        case .copySummary: TodayReceiptWords.string("receipt.action.copy.help")
        case .acknowledge: TodayReceiptWords.string("receipt.action.ack.help")
        }
    }

    var symbol: String {
        switch self {
        case .openAgents: "person.crop.rectangle.stack"
        case .copySummary: "doc.on.doc"
        case .acknowledge: "checkmark.circle"
        }
    }

    /// Open: Command-O. Copy Summary: Shift-Command-C. Acknowledge: Command-Return.
    var shortcut: KeyboardShortcut {
        switch self {
        case .openAgents: KeyboardShortcut("o", modifiers: .command)
        case .copySummary: KeyboardShortcut("c", modifiers: [.command, .shift])
        case .acknowledge: KeyboardShortcut(.return, modifiers: .command)
        }
    }
}

/// What the card says it is doing.
enum TodayReceiptPhase: Equatable {
    case idle
    case copied
    case acknowledging
    case acknowledged
    case failed
}

/// The state and actions of one receipt card. The window gives it the three effects; the view only calls `perform`.
@Observable @MainActor
final class TodayReceiptController {
    private(set) var phase: TodayReceiptPhase = .idle
    private let openAgents: () -> Void
    private let copy: (String) -> Void
    private let acknowledge: () async -> Bool
    private let summaryText: () -> String

    init(
        summary: @escaping () -> String,
        openAgents: @escaping () -> Void,
        copy: @escaping (String) -> Void,
        acknowledge: @escaping () async -> Bool
    ) {
        summaryText = summary
        self.openAgents = openAgents
        self.copy = copy
        self.acknowledge = acknowledge
    }

    func isEnabled(_ action: TodayReceiptAction) -> Bool {
        switch action {
        case .acknowledge: phase != .acknowledging && phase != .acknowledged
        default: true
        }
    }

    func perform(_ action: TodayReceiptAction) {
        guard isEnabled(action) else { return }
        switch action {
        case .openAgents:
            openAgents()
        case .copySummary:
            copy(summaryText())
            // Copying never undoes an acknowledge, a pending acknowledge or a failure message.
            if phase == .idle || phase == .copied { phase = .copied }
        case .acknowledge:
            phase = .acknowledging
            Task { phase = await acknowledge() ? .acknowledged : .failed }
        }
    }

    func retry() { perform(.acknowledge) }
}
