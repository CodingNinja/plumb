import Foundation
import PlumbClient
import SwiftUI

/// One review model per repository for the proposal cards on Today, so a card in All repositories applies, rejects or
/// sets aside through the same model (and sentences) as the review sheet. Made on first use.
@MainActor
public final class TodayProposalModels {
    private let backend: any ShellBackend
    private var models: [String: ProposalReviewModel] = [:]

    public init(backend: any ShellBackend) { self.backend = backend }

    public func model(for repoID: String) -> ProposalReviewModel {
        if let existing = models[repoID] { return existing }
        let made = ProposalReviewModel(repoID: repoID, backend: backend)
        models[repoID] = made
        return made
    }

    /// The proposal a Today item stands for: item ids read `<repo id>.proposal:<proposal id>` (the daemon's own scheme).
    nonisolated public static func proposalID(ofItem itemID: String) -> String? {
        guard let range = itemID.range(of: ".proposal:") else { return nil }
        let id = String(itemID[range.upperBound...])
        return id.isEmpty ? nil : id
    }

    /// The repository an item id starts with.
    nonisolated public static func repoID(ofItem itemID: String) -> String? {
        guard let range = itemID.range(of: ".proposal:") else { return nil }
        return String(itemID[..<range.lowerBound])
    }
}

extension EnvironmentValues {
    /// The window's proposal models for Today's proposal cards; nil outside Today.
    @Entry var todayProposalModels: TodayProposalModels?
}
