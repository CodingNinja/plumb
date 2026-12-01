import Observation
import PlumbClient
import PlumbDesign
import SwiftUI

/// Whether plumbd knows any repository yet, asked once when the window first connects. The sidebar's own list
/// starts empty before its first answer, so it alone cannot tell "none yet" from "not loaded yet" (ONB-02).
@MainActor
@Observable
final class RepositoryPresence {
    /// True once plumbd answered with no repositories; false before an answer and once there is one.
    private(set) var isEmpty = false
    @ObservationIgnored private var asked = false

    /// Asks plumbd once; a failed ask leaves `isEmpty` false (the connection states say what is wrong).
    func load(backend: any ShellBackend) async {
        guard !asked else { return }
        asked = true
        if let rows = try? await backend.reposList(ReposListParams()).repos {
            isEmpty = rows.isEmpty
        }
    }
}

/// The first-run pane: what Plumb is and the one thing to do next, as Apple's apps greet a person with nothing set up
/// yet (ONB-02). The button starts the host's Add Repository flow; without one, one calm line says it is coming.
struct WelcomeView: View {
    let addRepository: (@MainActor @Sendable () -> Void)?

    var body: some View {
        ContentUnavailableView {
            Label { Text(ShellText.window("window.welcome.title")) } icon: { Image(systemName: "folder.badge.plus") }
        } description: {
            Text(ShellText.window("window.welcome.message"))
        } actions: {
            if let addRepository {
                Button(action: addRepository) { Text(ShellText.window("window.welcome.add")) }
                    .buttonStyle(.borderedProminent)
                    .keyboardShortcut(.defaultAction)
                    .accessibilityIdentifier("welcome.addRepository")
            } else {
                Text(ShellText.window("window.welcome.coming"))
                    .font(.ds.callout)
                    .foregroundStyle(Color.ds.labelSecondary)
                    .multilineTextAlignment(.center)
            }
        }
        .accessibilityIdentifier("welcome")
    }
}
