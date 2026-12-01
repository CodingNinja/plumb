import Foundation
import Observation

/// The three tabs of the Repository page (APP_DESIGN 4.5.23), in the order they show.
enum RepositoryPageTab: String, CaseIterable, Identifiable, Hashable, Sendable {
    case briefing
    case quality
    case integrations

    var id: String { rawValue }

    var title: LocalizedStringResource {
        switch self {
        case .briefing: RepositoryPageText.string("repository.tab.briefing")
        case .quality: RepositoryPageText.string("repository.tab.quality")
        case .integrations: RepositoryPageText.string("repository.tab.integrations")
        }
    }

    var help: LocalizedStringResource {
        switch self {
        case .briefing: RepositoryPageText.string("repository.tab.briefing.help")
        case .quality: RepositoryPageText.string("repository.tab.quality.help")
        case .integrations: RepositoryPageText.string("repository.tab.integrations.help")
        }
    }
}

/// The page's state: which tab is showing. The tab a person last picked stays while they are on the page.
@MainActor @Observable
final class RepositoryPageModel {
    var tab: RepositoryPageTab = .briefing
}
