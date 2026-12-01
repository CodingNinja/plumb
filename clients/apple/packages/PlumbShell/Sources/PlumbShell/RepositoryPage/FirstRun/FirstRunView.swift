import PlumbClient
import PlumbDesign
import SwiftUI

extension View {
    /// Hooks the first-run experience onto a window: moves it to the Repository page after a repository is added,
    /// and shows the "Understand <name>" card at the top of that page.
    func firstRunHandoff(window: WindowModel, repoName: String?, source: (any RepositoryBriefing)?) -> some View {
        modifier(FirstRunHandoff(window: window, repoName: repoName, source: source))
    }
}

private struct FirstRunHandoff: ViewModifier {
    let window: WindowModel
    let repoName: String?
    let source: (any RepositoryBriefing)?
    private var coordinator: FirstRunCoordinator { .shared }

    private var showsCard: Bool {
        guard let id = coordinator.activeRepoID else { return false }
        return window.route.repo.repoID == id && window.route.destination == .repository
    }

    func body(content: Content) -> some View {
        content
            .onAppear {
                coordinator.briefingSource = source
                handoff()
            }
            .onChange(of: coordinator.needsNavigation) { handoff() }
            .onChange(of: window.route.repo) { handoff() }
            .safeAreaInset(edge: .top, spacing: 0) {
                if showsCard, let id = coordinator.activeRepoID {
                    FirstRunCard(repoID: id, repoName: repoName, window: window, source: source)
                        .id(id)
                }
            }
    }

    private func handoff() {
        guard coordinator.needsNavigation, let id = coordinator.activeRepoID, window.route.repo.repoID == id else { return }
        coordinator.navigationDone()
        window.show(.repository)
    }
}

/// "Understand <name>": a count of documents that climbs while Plumb reads, then two gentle offers.
private struct FirstRunCard: View {
    let repoID: String
    let repoName: String?
    let window: WindowModel
    let source: (any RepositoryBriefing)?

    @State private var found: Int = 0
    @State private var finished = false
    @State private var unreadable = false
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    private var name: String { repoName ?? FirstRunText.plain("firstrun.thisRepository") }

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            HStack(alignment: .firstTextBaseline) {
                Text(FirstRunText.string("firstrun.title \(name)"))
                    .font(.ds.headline)
                    .accessibilityAddTraits(.isHeader)
                Spacer()
                Button {
                    FirstRunCoordinator.shared.dismiss()
                } label: {
                    Text(FirstRunText.string("firstrun.dismiss"))
                }
                .buttonStyle(.link)
                .help(Text(FirstRunText.string("firstrun.dismiss.help")))
            }
            HStack(spacing: DS.Space.s) {
                if !finished && !unreadable { ProgressView().controlSize(.small) }
                Text(statusLine)
                    .font(.ds.body)
                    .foregroundStyle(.secondary)
                    .contentTransition(.numericText())
                    .animation(reduceMotion ? nil : .default, value: found)
            }
            .accessibilityElement(children: .combine)
            if finished {
                HStack(spacing: DS.Space.m) {
                    Button { window.show(.today) } label: {
                        Text(FirstRunText.string("firstrun.offer.attention"))
                    }
                    .help(Text(FirstRunText.string("firstrun.offer.attention.help")))
                    Button {
                        FirstRunCoordinator.shared.exportBriefing(repoID: repoID, repoName: repoName)
                    } label: {
                        Text(FirstRunText.string("firstrun.offer.export"))
                    }
                    .help(Text(FirstRunText.string("firstrun.offer.export.help")))
                }
            }
        }
        .padding(DS.Space.m)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(.bar)
        .overlay(alignment: .bottom) { Divider() }
        .accessibilityElement(children: .contain)
        .task { await follow() }
    }

    private var statusLine: LocalizedStringResource {
        if unreadable { return FirstRunText.string("firstrun.unreadable") }
        if finished { return FirstRunText.string("firstrun.done \(found)") }
        return FirstRunText.string("firstrun.found \(found)")
    }

    /// Reads the briefing every couple of seconds so the count climbs, until Plumb has finished reading.
    private func follow() async {
        guard let source else { unreadable = true; return }
        while !Task.isCancelled {
            do {
                let b = try await source.reposBriefing(ReposBriefingParams(repoID: repoID))
                found = Int(b.docsFound)
                if b.state != .scanning { finished = true; return }
            } catch is CancellationError {
                return
            } catch {
                if found == 0 { unreadable = true; return }
            }
            try? await Task.sleep(for: .seconds(2))
        }
    }
}
