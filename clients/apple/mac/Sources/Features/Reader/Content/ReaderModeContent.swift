import AppKit
import Observation
import PlumbDesign
import PlumbRender
import SwiftUI

/// Source and Changes since verified (APP_DESIGN 4.5.9), on the same paper as Rendered: the mode's document in a
/// TextKit reader view. The models are PlumbRender's (m6b-19); this only hosts them.
@MainActor
@Observable
final class ReaderModeController {
    private(set) var source: SourceModeModel?
    private(set) var changes: ChangesModeModel?
    /// Putting a mode's text on screen failed (a real failure, not a superseded install).
    private(set) var installError: ReaderError?
    @ObservationIgnored private var panelsID: ObjectIdentifier?

    /// Prepares the model of `mode` for the session's open document and loads it.
    func reportInstall(failure: (any Error)?) {
        installError = failure.map { ReaderError(kind: .render, details: ["reason": String(describing: $0)]) }
    }

    func load(_ mode: ReaderMode, session: ReaderSession) async {
        guard let panels = session.panels else { return }
        installError = nil
        if panelsID != ObjectIdentifier(panels) {
            panelsID = ObjectIdentifier(panels)
            source = nil
            changes = nil
        }
        switch mode {
        case .source:
            let model = source ?? SourceModeModel(panels: panels, rendered: session.document, context: session.context, note: session.tooLargeNote)
            source = model
            await model.rebuild(context: session.context)
            await model.ensureLoaded(sourceOffset: session.readingSourceOffset)
            // Find searches the text that is installed, so the rest of the source follows in the background: a search
            // that says "not found" must mean the whole file, not only the part scrolled so far (SRC-03).
            while model.hasMore, model.error == nil, !Task.isCancelled {
                await model.loadMore()
            }
        case .changesSinceVerified:
            guard let rendered = session.document else { return }
            let model = changes ?? ChangesModeModel(panels: panels, rendered: rendered, context: session.context)
            changes = model
            model.rebuild(context: session.context)
            await model.load()
        case .rendered:
            break
        }
    }
}

struct ReaderModeContent: View {
    let model: ReaderWindowModel
    @State private var controller = ReaderModeController()

    private struct LoadKey: Hashable {
        var mode: ReaderMode
        var panels: ObjectIdentifier?
        var context: RenderContext
    }

    private var session: ReaderSession { model.session }

    var body: some View {
        VStack(spacing: 0) {
            content
            if let note = footnote {
                Text(verbatim: note)
                    .font(Font.ds.caption)
                    .foregroundStyle(Color.ds.labelTertiary)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.horizontal, DS.Space.l)
                    .padding(.vertical, DS.Space.s)
            }
        }
        .background(Color.ds.bgReader)
        .task(id: LoadKey(mode: session.effectiveMode, panels: session.panels.map(ObjectIdentifier.init), context: session.context)) {
            await controller.load(session.effectiveMode, session: session)
        }
    }

    @ViewBuilder private var content: some View {
        if let failure = controller.installError {
            unavailable(failure.message)
        } else {
            switch session.effectiveMode {
            case .source:
                if let source = controller.source {
                    if let document = source.document {
                        ModeTextHost(
                            session: session, extensions: model.composition.extensions, document: document, generation: source.generation,
                            evidence: session.evidenceFocus,
                            onScrollStop: {
                                _ in if source.hasMore {
                                    Task { await source.loadMore() }
                                }
                            },
                            onInstall: { controller.reportInstall(failure: $0) }
                        )
                    } else if let error = source.error {
                        unavailable(error.message)
                    } else {
                        loading
                    }
                } else {
                    loading
                }
            case .changesSinceVerified:
                if let changes = controller.changes {
                    if let document = changes.document {
                        ModeTextHost(
                            session: session, extensions: model.composition.extensions, document: document, generation: 0, evidence: nil,
                            onScrollStop: { _ in },
                            onInstall: { controller.reportInstall(failure: $0) }
                        )
                    } else if let error = changes.error {
                        unavailable(error.message)
                    } else {
                        loading
                    }
                } else {
                    loading
                }
            case .rendered:
                EmptyView()
            }
        }
    }

    /// The mode's text is not ready: the sentence at once, a spinner only after about 150 ms.
    private var loading: some View {
        ReaderLoadingView(text: ReaderText.string("mode.loading"))
    }

    /// The mode could not be shown: what happened, and Try Again.
    private func unavailable(_ message: String) -> some View {
        ReaderUnavailableView(message: message, retry: { Task { await reload() } })
    }

    private func reload() async {
        await controller.load(session.effectiveMode, session: session)
    }

    private var footnote: String? {
        switch session.effectiveMode {
        case .changesSinceVerified: controller.changes?.note
        default: nil
        }
    }
}

/// Hosts a `ReaderTextView` for one mode document: installs it when it changes (the view appends only new pages),
/// and reports scroll stops to the session so the reading position carries across modes.
private struct ModeTextHost: NSViewRepresentable {
    let session: ReaderSession
    let extensions: RenderExtensions
    let document: RenderDocument
    let generation: Int
    /// The finding's span to mark (the Source view only: its lines map one to one).
    let evidence: EvidenceFocus?
    let onScrollStop: (Int) -> Void
    /// Tells the pane whether putting the text on screen failed (nil: it worked).
    let onInstall: ((any Error)?) -> Void

    func makeCoordinator() -> Coordinator {
        Coordinator()
    }

    func makeNSView(context _: Context) -> ReaderTextView {
        ReaderTextView(extensions: extensions)
    }

    func updateNSView(_ view: ReaderTextView, context: Context) {
        let appearance = context.environment.dsAppearance
        if view.dsAppearance != appearance {
            view.dsAppearance = appearance
        }
        view.onScrollStop = { [session, onScrollStop] offset in
            session.updateReadingPosition(sourceOffset: offset)
            onScrollStop(offset)
        }
        view.onEvidenceDismissed = { [session] in session.clearEvidenceFocus() }
        let coordinator = context.coordinator
        coordinator.evidence = evidence
        let key = Coordinator.Key(id: document.id, blocks: document.blocks.count, generation: generation, context: session.context)
        guard key != coordinator.installed else {
            coordinator.markEvidence(in: view)
            return
        }
        let first = coordinator.installed == nil || coordinator.installed?.generation != generation
        coordinator.installed = key
        coordinator.task?.cancel()
        let offset = session.readingSourceOffset
        let sessionContext = session.context
        let document = document
        let onInstall = onInstall
        coordinator.task = Task { @MainActor [weak view] in
            guard let view else { return }
            do {
                try await view.install(document, context: sessionContext)
                onInstall(nil)
            } catch {
                // A superseded install is not a failure; anything else would leave a blank pane, so say so.
                if !(error is CancellationError), !(error is ReaderInstallError), !Task.isCancelled {
                    onInstall(error)
                }
                return
            }
            if first {
                _ = view.scrollTo(sourceOffset: offset)
            }
            coordinator.markEvidence(in: view)
        }
    }

    @MainActor
    final class Coordinator {
        struct Key: Equatable {
            var id: RenderDocument.ID
            var blocks: Int
            var generation: Int
            var context: RenderContext
        }

        var installed: Key?
        var task: Task<Void, Never>?
        var evidence: EvidenceFocus?
        private var markedEvidence = -1

        /// Marks the finding's span once the view holds it (each request once); Source pages arrive as the reader scrolls.
        func markEvidence(in view: ReaderTextView) {
            guard let focus = evidence, focus.phase == .show, focus.id != markedEvidence else { return }
            if view.showEvidence(focus) {
                markedEvidence = focus.id
            }
        }
    }
}
