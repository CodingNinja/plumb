import AppKit
import PlumbDesign
import PlumbRender
import PlumbShell
import SwiftUI

/// The reader's content in a window (APP_DESIGN 4.5.9): the Rendered screen, or the Source and Changes modes, on
/// solid paper. No glass anywhere in here (APP_DESIGN 5.2); the window's chrome is next door in `Chrome/`.
struct ReaderContentView: View {
    let model: ReaderWindowModel
    /// The document's AI one-liner under the header (m89-15), over this window's connection.
    @State private var aiReadings: AIReadingStore?

    var body: some View {
        VStack(spacing: 0) {
            // While plumbd is out of reach a document already on screen stays, with a slim notice above it.
            if model.session.document != nil {
                ConnectionBanner(connection: model.connection)
            }
            if let commit = model.route.commit {
                ViewAtCommitBanner(model: model, commit: commit)
            }
            if let notice = model.evidenceNotice {
                EvidenceChangedNotice(text: notice)
            }
            content
        }
        // A document that cannot open because plumbd is out of reach shows the offline state, not a spinner.
        .overlay {
            if model.session.document == nil {
                ReaderConnectionOverlay(connection: model.connection)
            }
        }
        .scrollEdgeEffectStyle(.soft, for: .top)
        .environment(\.readerHeaderAccessory, headerAccessory)
        .task { if aiReadings == nil { aiReadings = AIReadingStore(client: model.app.client.api) } }
        .onChange(of: model.session.visibleOverlays) { model.refreshPinCount() }
        .onChange(of: model.session.claimsLens) { model.refreshPinCount() }
        .onChange(of: LocatorKey(session: model.session)) {
            model.applyRouteAnchor()
            model.refreshPinCount()
        }
    }

    private var headerAccessory: (@MainActor (String) -> AnyView)? {
        guard let aiReadings, let repoID = model.repoID else { return nil }
        return { docUID in AnyView(AIReaderSummary(store: aiReadings, repoID: repoID, docUID: docUID)) }
    }

    private var content: some View {
        Group {
            if let problem = model.routeProblem {
                ReaderRouteProblemView(text: problem)
            } else if model.session.effectiveMode == .rendered || model.session.state == .tooLarge {
                ReaderScreen(
                    session: model.session,
                    composition: model.composition,
                    branch: model.branch,
                    actions: ReaderScreenActions(
                        openSuccessor: { model.openSuccessor($0) },
                        locate: { model.openInEditor() },
                        showFindings: { model.inspectorTab = .findings; model.inspectorShown = true },
                        openFinding: { model.openFinding(id: $0) }
                    ),
                    clock: model.clock
                )
                .background(ReaderViewLocator(key: LocatorKey(session: model.session)) { model.textViewChanged($0) })
            } else {
                ReaderModeContent(model: model)
            }
        }
    }
}

/// The reader's offline state over a window with no document yet: the shared unavailable view on paper, only while the
/// connection is offline (one tick a second applies the quiet period of a young drop).
struct ReaderConnectionOverlay: View {
    let connection: ConnectionModel

    var body: some View {
        TimelineView(.periodic(from: .now, by: 1)) { _ in
            if connection.presentation == .offline || connection.presentation == .stopped {
                ConnectionUnavailableView(connection: connection)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    .background(Color.ds.bgReader)
            }
        }
    }
}

/// "The text this finding points to has changed." One line under the toolbar, in both modes; no sheet, no error.
struct EvidenceChangedNotice: View {
    let text: String

    var body: some View {
        Text(verbatim: text)
            .font(Font.ds.caption)
            .foregroundStyle(Color.ds.labelSecondary)
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, DS.Space.l)
            .padding(.vertical, DS.Space.s)
            .background(Color.ds.bgReader)
            .accessibilityIdentifier("reader.evidenceChanged")
    }
}

/// What changes when the rendered text view may have appeared or been replaced.
struct LocatorKey: Hashable {
    var document: String?
    var blocks: Int
    var generation: Int

    @MainActor
    init(session: ReaderSession) {
        document = session.document.map { "\($0.id)" }
        blocks = session.document?.blocks.count ?? 0
        generation = session.layoutGeneration
    }
}

/// A route that names no repository or document plumbd has: one sentence (ReaderRouteError.message).
private struct ReaderRouteProblemView: View {
    let text: String

    var body: some View {
        Text(verbatim: text)
            .font(Font.ds.callout)
            .foregroundStyle(Color.ds.labelSecondary)
            .padding(DS.Space.xl)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(Color.ds.bgReader)
    }
}
