import PlumbRender
import PlumbShell
import SwiftUI

/// What a pop-out reader window shows (APP_DESIGN 4.2: `WindowGroup(for: DocumentRoute.self)`): a document of one
/// repository, named by its uid or, when the caller only has it, its repository-relative path. Codable so SwiftUI
/// restores the window; Hashable so opening the same document again focuses the window that has it.
///
/// `evidence` (the lines a finding points at) is not part of the route's identity: a second finding of a document
/// that is already open focuses its window and the window marks the new span (`ReaderWindowRegistry`), instead of
/// opening one window per finding. It is part of the coded value, so a restored window marks its span again.
struct DocumentRoute: Codable, Hashable, Sendable {
    /// Nil only for a launch argument that names no repository: the first one plumbd lists is used.
    var repoID: String?
    var docUID: String?
    /// Repository-relative path, as the wire gives it. Used when `docUID` is nil.
    var path: String?
    /// A heading anchor to scroll to once the text is up.
    var anchor: String?
    /// The lines of the document a finding points at: the reader marks just that span once the text is up.
    /// Absent in routes saved before it existed (they still decode).
    var evidence: EvidenceTarget?
    /// Reads the document as of this commit (the History tab's "View at this commit"); nil reads the default branch.
    var commit: String?
    /// `.verify` opens the window with the Verify sheet showing.
    var intent: DocumentOpening.Intent = .open

    init(
        repoID: String? = nil,
        docUID: String? = nil,
        path: String? = nil,
        anchor: String? = nil,
        evidence: EvidenceTarget? = nil,
        commit: String? = nil,
        intent: DocumentOpening.Intent = .open
    ) {
        self.repoID = repoID
        self.docUID = docUID
        self.path = path
        self.anchor = anchor
        self.evidence = evidence
        self.commit = commit
        self.intent = intent
    }

    static func == (lhs: DocumentRoute, rhs: DocumentRoute) -> Bool {
        lhs.repoID == rhs.repoID && lhs.docUID == rhs.docUID && lhs.path == rhs.path && lhs.anchor == rhs.anchor
            && lhs.commit == rhs.commit && lhs.intent == rhs.intent
    }

    func hash(into hasher: inout Hasher) {
        hasher.combine(repoID)
        hasher.combine(docUID)
        hasher.combine(path)
        hasher.combine(anchor)
        hasher.combine(commit)
        hasher.combine(intent)
    }

    /// The route of a shell "Open" or "Verify" action (m7a's wiring hands `DocumentOpening` this app's opener).
    init(_ request: DocumentOpening.Request) {
        self.init(
            repoID: request.repoID, docUID: request.docUID, path: request.path, anchor: request.anchor, evidence: request.evidence,
            intent: request.intent
        )
    }

    /// The route a `plumb://repo/<id>/doc/<uid>#<anchor>` link names; nil for any other link.
    init?(url: URL) {
        guard let link = PlumbLink(url: url), case let .document(repoID, docUID, anchor) = link.target else { return nil }
        self.init(repoID: repoID, docUID: docUID, anchor: anchor)
    }

    /// The route a `-PlumbOpenDoc` value names: a document link, a document uid (`d_...`) or a repository-relative
    /// path. Nil for an empty value.
    init?(launchValue: String) {
        let value = launchValue.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !value.isEmpty else { return nil }
        if let url = URL(string: value), url.scheme == PlumbLink.scheme {
            self.init(url: url)
        } else if value.hasPrefix("d_"), !value.contains("/") {
            self.init(docUID: value)
        } else {
            self.init(path: value)
        }
    }

    /// True when the route names a document at all.
    var namesDocument: Bool { docUID != nil || path != nil }
}

/// The pop-out reader windows and the reader's menu commands. One `ReaderAppModel` serves every window, so there is
/// one reader connection to plumbd per app, not per window. PlumbApp registers this once.
struct DocumentWindowScene: Scene {
    @State private var app = ReaderAppModel()

    var body: some Scene {
        WindowGroup(ReaderText.string("window.title"), for: DocumentRoute.self) { $route in
            DocumentWindowHost(route: $route, app: app)
        }
        .defaultSize(ReaderAppearanceOptions.launch.windowSize ?? CGSize(width: 1240, height: 820))
        // Reader windows open on request; `-PlumbOpenDoc` is handed over by the first shell window (`ReaderLaunchHandoff`).
        .defaultLaunchBehavior(.suppressed)
        .commands { ReaderMenuCommands() }
    }
}

/// One reader window: waits for its route (given, or the launch argument's), then hosts the Reader chrome.
private struct DocumentWindowHost: View {
    @Binding var route: DocumentRoute?
    let app: ReaderAppModel
    @State private var model: ReaderWindowModel?
    @Environment(\.openWindow) private var openWindow

    var body: some View {
        Group {
            if let model {
                ReaderWindowView(model: model)
            } else {
                ProgressView().frame(minWidth: 480, minHeight: 320)
            }
        }
        .task(id: route) {
            if let route {
                if model?.sceneRoute != route {
                    model = app.makeWindowModel(
                        route: route,
                        openWindow: { openWindow(value: $0) },
                        openTab: { route, background in WindowTabbing.open(inBackground: background) { openWindow(value: route) } }
                    )
                }
            } else if let launch = app.takeLaunchRoute() {
                route = launch
            }
        }
    }
}
