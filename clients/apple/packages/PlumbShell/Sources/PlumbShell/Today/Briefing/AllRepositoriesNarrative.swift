import PlumbDesign
import SwiftUI

/// "All repositories": one short overview per repository, each under its own name and citing its own sources. Never one
/// blended story (design decision): what changed in one repository is not mixed with another's. A repository whose AI
/// reading is off or unavailable simply has no entry; with none at all the section draws nothing.
struct AllRepositoriesNarrative: View {
    let repos: [(id: String, name: String)]

    @Environment(\.aiReadings) private var store
    @Environment(\.openURL) private var openURL

    var body: some View {
        if let store, !repos.isEmpty {
            VStack(alignment: .leading, spacing: DS.Space.s) {
                ForEach(repos, id: \.id) { repo in
                    if let model = store.briefing(repoID: repo.id) {
                        AIOffHidden(model: model) {
                            VStack(alignment: .leading, spacing: DS.Space.xs) {
                                Text(verbatim: repo.name).font(Font.ds.headline).foregroundStyle(Color.ds.labelPrimary)
                                    .accessibilityAddTraits(.isHeader)
                                AINarrativeView(model: model) { ref in
                                    AIEvidenceOpening.open(ref, repoID: repo.id, documentOpening: nil, openURL: openURL)
                                }
                            }
                        }
                    }
                }
            }
            .accessibilityElement(children: .contain)
            .accessibilityLabel(Text(AIText.string("ai.briefing.all.a11y")))
        }
    }
}
