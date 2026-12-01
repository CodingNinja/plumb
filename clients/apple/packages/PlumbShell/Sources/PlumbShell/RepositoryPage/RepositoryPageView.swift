import PlumbDesign
import SwiftUI

/// The Repository page (M-3, APP_DESIGN 4.5.23): the repository's name, then three tabs (Briefing, Quality,
/// Integrations). Each tab's content is its own view (`BriefingTab`, `QualityTab`, `IntegrationsTab`).
struct RepositoryPageView: View {
    let repoName: String?
    let repoID: String?

    @State private var model = RepositoryPageModel()

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.m) {
            VStack(alignment: .leading, spacing: DS.Space.xs) {
                Text(verbatim: repoName ?? String(localized: RepositoryPageText.string("repository.page.title")))
                    .font(.ds.title2)
                    .accessibilityAddTraits(.isHeader)
                Text(RepositoryPageText.string("repository.subtitle"))
                    .font(.ds.caption).foregroundStyle(.secondary)
            }
            Picker(selection: $model.tab) {
                ForEach(RepositoryPageTab.allCases) { tab in
                    Text(tab.title).tag(tab).help(Text(tab.help))
                }
            } label: {
                Text(RepositoryPageText.string("repository.tabs.label"))
            }
            .pickerStyle(.segmented)
            .labelsHidden()
            .fixedSize()
            .accessibilityLabel(Text(RepositoryPageText.string("repository.tabs.label")))
            Divider()
            Group {
                switch model.tab {
                case .briefing: BriefingTab(repoID: repoID)
                case .quality: QualityTab(repoID: repoID)
                case .integrations: IntegrationsTab(repoID: repoID)
                }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        }
        .padding(DS.Space.l)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .onAppear { if let tab = RepositoryPageTabRequest.shared.take() { model.tab = tab } }
        .onChange(of: RepositoryPageTabRequest.shared.pending) { _, _ in
            if let tab = RepositoryPageTabRequest.shared.take() { model.tab = tab }
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Text(RepositoryPageText.string("repository.a11y.page \(repoName ?? "")")))
    }
}

/// A tab whose content a later ticket builds: a calm sentence that says where to look in the meantime.
struct RepositoryTabPlaceholder: View {
    let symbol: String
    let title: LocalizedStringResource
    let message: LocalizedStringResource

    var body: some View {
        ContentUnavailableView {
            Label { Text(title) } icon: { Image(systemName: symbol) }
        } description: {
            Text(message)
        }
    }
}
