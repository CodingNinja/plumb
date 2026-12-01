import PlumbClient
import SwiftUI

extension EnvironmentValues {
    /// What answers the Integrations tab (`repos.integrations`); nil when the host's backend can't. Set by the window root.
    @Entry var repositoryIntegrationsSource: (any RepositoryIntegrations)?
}

/// The Integrations tab of the Repository page: what Plumb installed for this repository, each removable (APP_DESIGN 4.5.23).
struct IntegrationsTab: View {
    let repoID: String?

    @Environment(\.repositoryIntegrationsSource) private var source

    var body: some View {
        IntegrationsTabContent(model: IntegrationsModel(source: source, repoID: repoID))
            .id(repoID)
    }
}

private struct IntegrationsTabContent: View {
    @State var model: IntegrationsModel

    var body: some View {
        Group {
            switch model.phase {
            case .loading:
                StateView(.loading(IntegrationsText.string("integrations.loading")))
            case .loaded(let integrations):
                IntegrationsView(integrations: integrations, model: model)
            case .failed(let error):
                StateView(.failed(
                    title: IntegrationsText.string("integrations.failed.title"), message: error.copy,
                    action: StateAction(title: IntegrationsText.string("integrations.tryAgain")) { Task { await model.refresh() } }))
            case .unavailable:
                StateView(.empty(
                    symbol: "puzzlepiece.extension", title: IntegrationsText.string("integrations.unavailable.title"),
                    message: IntegrationsText.string("integrations.unavailable.message"), action: nil))
            case .noRepository:
                StateView(.empty(
                    symbol: "puzzlepiece.extension", title: IntegrationsText.string("integrations.norepo.title"),
                    message: IntegrationsText.string("integrations.norepo.message"), action: nil))
            }
        }
        .task { await model.reload() }
    }
}
