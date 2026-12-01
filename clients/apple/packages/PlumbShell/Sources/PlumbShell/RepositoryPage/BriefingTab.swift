import PlumbClient
import SwiftUI

extension EnvironmentValues {
    /// What answers the Briefing (`repos.briefing`); nil when the host's backend can't. Set by the window root.
    @Entry var repositoryBriefingSource: (any RepositoryBriefing)?
}

/// The Briefing tab of the Repository page: what this project is, its systems, what to read first (APP_DESIGN 4.5.2).
struct BriefingTab: View {
    let repoID: String?

    @Environment(\.repositoryBriefingSource) private var source

    var body: some View {
        BriefingTabContent(model: BriefingModel(source: source, repoID: repoID))
            .id(repoID)
    }
}

private struct BriefingTabContent: View {
    @State var model: BriefingModel

    var body: some View {
        Group {
            switch model.phase {
            case .loading:
                StateView(.loading(BriefingText.string("briefing.loading")))
            case .loaded(let briefing):
                if briefing.state == .empty {
                    StateView(.empty(
                        symbol: "text.page", title: BriefingText.string("briefing.empty.title"),
                        message: BriefingText.string("briefing.empty.message"), action: nil))
                } else {
                    BriefingView(briefing: briefing) { Task { await model.refresh() } }
                }
            case .failed(let error):
                StateView(.failed(
                    title: BriefingText.string("briefing.failed.title"), message: error.copy,
                    action: StateAction(title: BriefingText.string("briefing.tryAgain")) { Task { await model.refresh() } }))
            case .unavailable:
                StateView(.empty(
                    symbol: "text.page", title: BriefingText.string("briefing.unavailable.title"),
                    message: BriefingText.string("briefing.unavailable.message"), action: nil))
            case .noRepository:
                StateView(.empty(
                    symbol: "text.page", title: BriefingText.string("briefing.norepo.title"),
                    message: BriefingText.string("briefing.norepo.message"), action: nil))
            }
        }
        .task { await model.run() }
    }
}
