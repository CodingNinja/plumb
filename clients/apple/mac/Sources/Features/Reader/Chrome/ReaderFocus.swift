import Observation
import PlumbShell
import SwiftUI

struct ReaderWindowKey: FocusedValueKey {
    typealias Value = ReaderWindowModel
}

extension FocusedValues {
    /// The focused reader window: every Reader command acts on it (nil when a window of another kind has the focus).
    var readerWindow: ReaderWindowModel? {
        get { self[ReaderWindowKey.self] }
        set { self[ReaderWindowKey.self] = newValue }
    }
}

/// The reader window as the shell's View menu sees it (⌥⌘I Show/Hide Inspector, ⇧⌘H Show/Hide Hypotheses are the
/// shell's own items; they act on whichever window is focused). A reader window has no sidebar or destinations, so
/// those parts are inert; Back and Forward walk its own history, Up (⌘↑) opens the folder page of the folder the
/// document is in, and Previous / Next Document (⌃⌘↑, ⌃⌘↓) step through that folder (b2-40).
@MainActor
@Observable
final class ReaderWindowCommandTarget: ShellWindowControlling {
    @ObservationIgnored private weak var model: ReaderWindowModel?
    let route: WindowRoute
    /// Opens a folder page in a main window; set by the window's view, which has `openWindow`.
    /// `select` is the document you came from: the page opens with it highlighted (Show in Enclosing Folder).
    @ObservationIgnored var openFolder: (@MainActor (_ repoID: String, _ path: String, _ select: String?) -> Void)?

    init(model: ReaderWindowModel) {
        self.model = model
        route = WindowRoute(repo: model.route.repoID.map { .repo(id: $0) } ?? .all)
    }

    func show(_: SidebarDestination) {}
    /// The reader window's own history (⌘[ and ⌘]): documents followed in this window or tab.
    var canGoBack: Bool { model?.canGoBack ?? false }
    var canGoForward: Bool { model?.canGoForward ?? false }
    var canGoUp: Bool { model?.repoID != nil && model?.jumpBar.folder != nil && openFolder != nil }
    func goBack() {
        model?.goBack()
    }

    func goForward() {
        model?.goForward()
    }

    func goUp() {
        guard let model, let repoID = model.repoID, let folder = model.jumpBar.folder else { return }
        openFolder?(repoID, folder, model.documentPath)
    }
    func toggleSidebar() {}
    func toggleInspector() {
        model?.toggleInspector()
    }

    var showsHypotheses: Bool {
        get { model?.session.showHypotheses ?? true }
        set { model?.session.showHypotheses = newValue }
    }

    var lensID: String { LensCatalog.build.id }
    var lens: LensDefinition { LensCatalog.build }
    func setLens(_: String) {}
    func isAvailable(_: SidebarDestination) -> Bool {
        false
    }

    var isSidebarVisible: Bool { false }
    var inspectorVisible: Bool { model?.inspectorShown ?? false }
}

extension ReaderWindowCommandTarget: DocumentNeighbourNavigating {
    func canGoToNeighbour(_ offset: Int) -> Bool {
        model?.jumpBar.neighbour(offset) != nil
    }

    func goToNeighbour(_ offset: Int) {
        guard let model, let document = model.jumpBar.neighbour(offset) else { return }
        model.openFromJumpBar(document)
    }
}
