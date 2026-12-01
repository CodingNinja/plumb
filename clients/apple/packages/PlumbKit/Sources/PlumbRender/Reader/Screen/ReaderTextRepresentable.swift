#if os(macOS)
    import AppKit
    import PlumbDesign
    import SwiftUI

    /// Hosts the TextKit 2 reader view (m6b-05) for a session. The screen passes the session's values in as plain
    /// properties, so every change SwiftUI sees reaches `updateNSView`; the coordinator installs pages as they arrive,
    /// restores the reading position when the document is replaced, and tells the session about scroll stops (where
    /// staged background updates are committed, so the text never moves under the reader's eyes).
    struct ReaderTextRepresentable: NSViewRepresentable {
        let session: ReaderSession
        let extensions: RenderExtensions
        let composition: ReaderComposition?
        let document: RenderDocument
        let renderContext: RenderContext
        let layoutGeneration: Int
        let overlays: [RenderOverlay]
        let claimsLens: Bool
        let aiEnabled: Bool
        /// The finding's span to mark, once the session has decided it maps (`EvidenceFocus.phase == .show`).
        var evidence: EvidenceFocus?

        func makeCoordinator() -> Coordinator {
            Coordinator(session: session)
        }

        func makeNSView(context: Context) -> ReaderTextView {
            let view = ReaderTextView(extensions: extensions)
            context.coordinator.attach(view, composition: composition)
            return view
        }

        func updateNSView(_ view: ReaderTextView, context: Context) {
            let appearance = context.environment.dsAppearance
            if view.dsAppearance != appearance {
                view.dsAppearance = appearance
            }
            context.coordinator.sync(
                view, document: document, renderContext: renderContext, layoutGeneration: layoutGeneration, overlays: overlays,
                evidence: evidence
            )
            context.coordinator.syncGutter(claimsLens: claimsLens, aiEnabled: aiEnabled)
        }

        @MainActor
        final class Coordinator {
            private let session: ReaderSession
            private var requested: Request?
            private var restoredGeneration = -1
            /// The overlays of the latest update: installing a page takes a while, and the overlays that arrive meanwhile
            /// (the claims come after the first page) must be what is shown when it is done, not the ones it started with.
            private var latestOverlays: [RenderOverlay] = []
            private var task: Task<Void, Never>?
            /// The latest evidence request, and the one this view marked last (each request is marked once).
            private var latestEvidence: EvidenceFocus?
            private var markedEvidence = -1
            /// The gutter and code controls of the view; they live as long as the coordinator does.
            private var attachments: ReaderComposition.Attachments?

            private struct Request: Equatable {
                var id: RenderDocument.ID
                var blocks: Int
                var context: RenderContext
                var generation: Int
            }

            init(session: ReaderSession) {
                self.session = session
            }

            isolated deinit {
                task?.cancel()
            }

            func attach(_ view: ReaderTextView, composition: ReaderComposition?) {
                attachments = composition?.attach(to: view)
                session.attachedGutter = attachments?.gutter
                let session = session
                attachments?.presenter.onAction = { [weak session] action in
                    switch action {
                    case let .setFormatted(blockID, formatted): session?.setCodeFormat(blockID: blockID, formatted: formatted)
                    case let .setWrap(wrap): session?.setWrapCode(wrap)
                    }
                }
                view.onScrollStop = { offset in
                    session.updateReadingPosition(sourceOffset: offset)
                    session.commitPendingUpdates()
                }
                view.onEvidenceDismissed = { session.clearEvidenceFocus() }
            }

            /// Marks the finding's span once the view holds it; a view still receiving pages tries again after the next install.
            private func markEvidence(in view: ReaderTextView) {
                guard let focus = latestEvidence, focus.phase == .show, focus.id != markedEvidence else { return }
                if view.showEvidence(focus) {
                    markedEvidence = focus.id
                }
            }

            func syncGutter(claimsLens: Bool, aiEnabled: Bool) {
                guard let gutter = attachments?.gutter else { return }
                if gutter.aiEnabled != aiEnabled {
                    gutter.aiEnabled = aiEnabled
                }
                if gutter.isClaimsLensOn != claimsLens {
                    gutter.isClaimsLensOn = claimsLens
                }
            }

            /// Overlays go through the gutter (its lens style and fades), then the code cards redraw their line numbers.
            private func show(_ overlays: [RenderOverlay], in view: ReaderTextView) {
                guard let attachments else {
                    view.setOverlays(overlays)
                    return
                }
                attachments.gutter.show(overlays)
                attachments.presenter.overlaysChanged()
            }

            func sync(
                _ view: ReaderTextView, document: RenderDocument, renderContext: RenderContext, layoutGeneration: Int, overlays: [RenderOverlay],
                evidence: EvidenceFocus?
            ) {
                latestOverlays = overlays
                latestEvidence = evidence
                let request = Request(id: document.id, blocks: document.blocks.count, context: renderContext, generation: layoutGeneration)
                guard request != requested else {
                    if let gutter = attachments?.gutter {
                        if gutter.target != overlays {
                            show(overlays, in: view)
                        }
                    } else if view.overlays != overlays {
                        view.setOverlays(overlays)
                    }
                    markEvidence(in: view)
                    return
                }
                requested = request
                task?.cancel()
                let restore = restoredGeneration != layoutGeneration
                let session = session
                task = Task { @MainActor [weak view] in
                    guard let view else { return }
                    do {
                        try await view.install(document, context: renderContext)
                        session.reportInstall(failure: nil)
                    } catch {
                        // A superseded install is not a failure; anything else would leave a blank pane, so say so.
                        if !(error is CancellationError), !(error is ReaderInstallError), !Task.isCancelled {
                            session.reportInstall(failure: error)
                        }
                        return
                    }
                    guard !Task.isCancelled else { return }
                    show(latestOverlays, in: view)
                    if restore {
                        restoredGeneration = layoutGeneration
                        _ = view.scrollTo(sourceOffset: session.readingSourceOffset)
                    }
                    markEvidence(in: view)
                }
            }
        }
    }
#endif
