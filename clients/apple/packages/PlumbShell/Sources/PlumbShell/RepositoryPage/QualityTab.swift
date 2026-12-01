import SwiftUI

/// The Quality tab of the Repository page: mounts `QualityView` once the window gives it what it needs.
struct QualityTab: View {
    let repoID: String?
    @Environment(\.repositoryQualityContext) private var context

    var body: some View {
        if let context {
            QualityView(context: context).id(context.scope)
        } else {
            RepositoryTabPlaceholder(
                symbol: "checkmark.seal", title: RepositoryPageText.string("repository.tab.quality"),
                message: RepositoryPageText.string("repository.quality.soon")
            )
        }
    }
}
