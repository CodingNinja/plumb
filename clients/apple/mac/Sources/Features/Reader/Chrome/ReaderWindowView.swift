import AppKit
import PDFKit
import PlumbDesign
import PlumbRender
import PlumbShell
import SwiftUI

/// One reader window (APP_DESIGN 4.2, 4.5.9): the content, the Thread as a split on its right, the system inspector,
/// the system toolbar with Verify as its one prominent action, and the sheets.
struct ReaderWindowView: View {
    @Bindable var model: ReaderWindowModel
    @State private var commandTarget: ReaderWindowCommandTarget
    /// Edit > Find over the reader's text (⌘F opens the find bar, ⌘G and ⇧⌘G step, ⌘E takes the selection).
    @State private var findTarget = ReaderFindCommands()
    /// The window's content height, so a sheet is capped to fit inside it (HIG sheets).
    @State private var windowHeight: CGFloat = 720
    @Environment(\.openWindow) private var openWindow
    /// The profile (pp-07): the window subtitle says the folder in words for a reader and the raw path for a developer.
    @AppStorage(ReaderWording.profileKey) private var profileRaw = ""

    init(model: ReaderWindowModel) {
        self.model = model
        _commandTarget = State(initialValue: ReaderWindowCommandTarget(model: model))
    }

    /// The Thread, with its split view pane named for VoiceOver (`SplitPaneLabel`).
    private var threadPane: some View {
        ReaderThreadPane(session: model.session, textView: model.textView)
            .background(SplitPaneLabel(label: ReaderThreadPane.accessibilityName))
    }

    var body: some View {
        ReaderSplitLayout(threadShown: model.threadShown) {
            ReaderContentView(model: model)
                // The jump bar (b2-40): where this document is, one click from its folders and their neighbours.
                .safeAreaInset(edge: .top, spacing: 0) {
                    ReaderJumpBar(model: model.jumpBar, openFolder: { openFolder(repoID: $0, path: $1, select: $2) }, openDocument: { model.openFromJumpBar($0) })
                }
        } thread: {
            threadPane
        }
        .inspector(isPresented: $model.inspectorShown) {
            ReaderInspector(session: model.session, tab: $model.inspectorTab, actions: inspectorActions)
                .inspectorColumnWidth(min: 320, ideal: 340, max: 420)
        }
        .toolbar { ReaderToolbar(model: model) }
        // The window keeps its title (Window menu, Mission Control), but the toolbar does not show it: the wireframe's
        // toolbar (APP_DESIGN 4.5.9) is the mode picker and the actions, and at 960 pt the title pushed Verify into the
        // overflow menu. The document's own heading is on the page.
        .toolbar(removing: .title)
        .navigationTitle(model.title)
        .navigationSubtitle(ReaderHeaderModel.windowSubtitle(path: model.documentPath, wording: ReaderWording(profileRawValue: profileRaw)))
        .onGeometryChange(for: CGFloat.self) { $0.size.height } action: { windowHeight = $0 }
        .sheet(item: $model.sheet) { sheet in
            sheetContent(sheet)
                .readerSheetMaxHeight(max(320, windowHeight - 60))
        }
        .frame(minWidth: 760, minHeight: 480)
        .readerAppearance()
        .background(WindowContainerLabel(label: model.title, layout: [model.threadShown, model.inspectorShown, model.sheet != nil]))
        .nativeWindowTabs()
        .historyGestures(
            canGoBack: model.canGoBack, canGoForward: model.canGoForward, goBack: { model.goBack() }, goForward: { model.goForward() }
        )
        .focusedSceneValue(\.readerWindow, model)
        .focusedSceneValue(\.connectionCommandTarget, model.connection)
        .focusedSceneValue(\.windowCommandTarget, commandTarget)
        .focusedSceneValue(\.findCommandTarget, model.session.document == nil ? nil : findTarget)
        .task { await model.start() }
        .onReceive(NotificationCenter.default.publisher(for: .plumbOpenFilePage, object: model)) { note in
            guard let request = note.userInfo?[FilePageRequest.key] as? FilePageRequest else { return }
            openWindow(value: WindowRoute(repo: .repo(id: request.repoID), destination: .file(path: request.path)))
        }
        .onReceive(NotificationCenter.default.publisher(for: .plumbOpenTimeline, object: model)) { note in
            guard let repoID = note.userInfo?["repoID"] as? String else { return }
            openWindow(value: WindowRoute(repo: .repo(id: repoID), destination: .timeline))
        }
        .task(id: JumpBarPlace(repoID: model.repoID, path: model.documentPath, title: model.session.detail?.header.title)) {
            commandTarget.openFolder = { openFolder(repoID: $0, path: $1, select: $2) }
            await model.updateJumpBar()
        }
    }

    /// A folder page opens in a main window (focusing one that already shows it), as Finder's Enclosing Folder.
    private func openFolder(repoID: String, path: String, select: String? = nil) {
        openWindow(value: WindowRoute(repo: .repo(id: repoID), destination: .folder(path: path), select: select))
    }

    private var inspectorActions: ReaderInspectorActions {
        ReaderInspectorActions(
            openDocument: { model.openRelated(docUID: $0) },
            viewAtCommit: { model.viewAtCommit($0) },
            showImplementation: { model.toggleThread() },
            openFinding: { model.openFinding($0) },
            verify: { model.showVerify() }
        )
    }

    @ViewBuilder private func sheetContent(_ sheet: ReaderSheet) -> some View {
        switch sheet {
        case .verify:
            VerifySheetContent(session: model.session) { model.verifyClosed($0) }
        case let .cannotVerify(blocker):
            CannotVerifySheet(blocker: blocker) { model.sheet = nil }
        case let .refute(claimID):
            RefuteSheetContent(session: model.session, claimID: claimID) { _ in model.sheet = nil }
        case let .mermaid(request):
            MermaidZoomSheet(request: request) { model.sheet = nil }
        }
    }
}

private struct JumpBarPlace: Hashable {
    let repoID: String?
    let path: String?
    let title: String?
}

/// The reading column with the Thread as a split on its right. An `HSplitView` sizes each pane to its content's ideal
/// height and centres it, so with the Thread open the reading column collapsed to a band in the middle of the window.
/// Every pane here is told to take the full height (and the content the remaining width).
struct ReaderSplitLayout<Content: View, Thread: View>: View {
    static var contentMinWidth: CGFloat { 420 }
    static var threadMinWidth: CGFloat { 260 }

    let threadShown: Bool
    @ViewBuilder let content: Content
    @ViewBuilder let thread: Thread

    var body: some View {
        HSplitView {
            content
                .frame(minWidth: Self.contentMinWidth, maxWidth: .infinity, maxHeight: .infinity)
            if threadShown {
                thread
                    .frame(minWidth: Self.threadMinWidth, idealWidth: 340, maxWidth: 560, maxHeight: .infinity)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}

/// The toolbar: the mode picker, Show implementation and Open as glass buttons, Verify as the one prominent action,
/// then the inspector toggle (APP_DESIGN 4.2). System toolbar only: nothing sets a background or a style on it.
struct ReaderToolbar: ToolbarContent {
    let model: ReaderWindowModel

    var body: some ToolbarContent {
        ToolbarItemGroup(placement: .navigation) {
            Button { model.goBack() } label: {
                Label(ReaderText.string("toolbar.back"), systemImage: "chevron.backward")
            }
            .help(ReaderText.string("toolbar.back.help"))
            .disabled(!model.canGoBack)
            .accessibilityIdentifier("reader.back")
            Button { model.goForward() } label: {
                Label(ReaderText.string("toolbar.forward"), systemImage: "chevron.forward")
            }
            .help(ReaderText.string("toolbar.forward.help"))
            .disabled(!model.canGoForward)
            .accessibilityIdentifier("reader.forward")
        }
        ToolbarItem(placement: .navigation) {
            Picker(ReaderText.string("toolbar.mode"), selection: Binding(get: { model.session.effectiveMode }, set: { model.setMode($0) })) {
                ForEach(model.session.availableModes, id: \.self) { mode in
                    // Short titles so the toolbar fits at the minimum width; the full names are in View › Reader.
                    Text(verbatim: ReaderModeLabels.short(mode.rawValue)).tag(mode)
                        .accessibilityLabel(Text(verbatim: mode.localizedName))
                }
            }
            .pickerStyle(.segmented)
            .labelsHidden()
            .help(ReaderModeLabels.help)
            .accessibilityIdentifier("reader.mode")
        }
        ToolbarItemGroup(placement: .primaryAction) {
            Button {
                model.toggleThread()
            } label: {
                Label(ReaderText.string("toolbar.implementation"), systemImage: "rectangle.righthalf.inset.filled")
            }
            .help(ReaderText.string("toolbar.implementation.help"))
            .disabled(!model.commandState.canShowImplementation && !model.threadShown)
            .accessibilityIdentifier("reader.implementation")

            Button {
                model.openInEditor()
            } label: {
                Label(ReaderText.string("toolbar.open"), systemImage: "square.and.pencil")
            }
            .help(ReaderText.string("toolbar.open.help"))
            .disabled(!model.commandState.canOpenInEditor)
            .accessibilityIdentifier("reader.open")
        }
        ToolbarSpacer(.fixed, placement: .primaryAction)
        ToolbarItem(placement: .primaryAction) {
            Button(ReaderText.string("toolbar.verify")) {
                model.showVerify()
            }
            .dsProminent()
            // Always on: when Verify cannot start, choosing it says why (Mail's way is a tooltip; a sheet is clearer here).
            .help(model.verifyBlocker?.message ?? ReaderText.string("toolbar.verify.help"))
        }
        ToolbarSpacer(.fixed, placement: .primaryAction)
        ToolbarItem(placement: .primaryAction) {
            Button {
                model.toggleInspector()
            } label: {
                Label(ReaderText.string("toolbar.inspector"), systemImage: "sidebar.trailing")
            }
            .help(ReaderText.string("toolbar.inspector.help"))
            .accessibilityIdentifier("reader.inspector")
        }
    }
}

/// Verify was chosen while it cannot start: one sentence on why and the next step, with Close.
private struct CannotVerifySheet: View {
    let blocker: VerifyBlocker
    let close: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.l) {
            Text(ReaderText.string("verify.blocked.title"))
                .font(Font.ds.title3)
                .accessibilityAddTraits(.isHeader)
            Text(blocker.message)
                .font(Font.ds.body)
                .foregroundStyle(Color.ds.labelPrimary)
                .fixedSize(horizontal: false, vertical: true)
            HStack {
                Spacer()
                Button(ReaderText.string("sheet.close"), action: close)
                    .keyboardShortcut(.defaultAction)
                    .accessibilityIdentifier("verify.blocked.close")
            }
        }
        .padding(DS.Space.xl)
        .frame(width: 420)
        .accessibilityIdentifier("verify.blocked")
    }
}

/// A diagram opened to full size: the PDF the well drew, so the sheet shows the same theme.
private struct MermaidZoomSheet: View {
    let request: MermaidZoomRequest
    let close: () -> Void

    var body: some View {
        VStack(spacing: 0) {
            ZoomedPDF(data: request.pdf)
            Divider()
            HStack {
                Spacer()
                Button(ReaderText.string("sheet.close"), action: close)
                    .keyboardShortcut(.cancelAction)
            }
            .padding(DS.Space.m)
        }
        .frame(
            minWidth: 520,
            idealWidth: min(max(request.size.width + 80, 520), 1100),
            minHeight: 360,
            idealHeight: min(max(request.size.height + 120, 360), 800)
        )
    }
}

private struct ZoomedPDF: NSViewRepresentable {
    let data: Data

    func makeNSView(context _: Context) -> PDFView {
        let view = PDFView()
        view.autoScales = true
        view.displayMode = .singlePage
        view.backgroundColor = NSColor.ds.bgReader
        view.document = PDFDocument(data: data)
        return view
    }

    func updateNSView(_: PDFView, context _: Context) {}
}

/// Names the split view pane that holds a SwiftUI view. `HSplitView` puts each pane in an AppKit view of its own, which
/// the accessibility audit (and VoiceOver) met as an unnamed area of the Thread's size (uit-03, 2026-11-28): the pane
/// appears after `WindowContainerLabel` has looked, so the pane names its own holder once it is in the window.
private struct SplitPaneLabel: NSViewRepresentable {
    let label: String

    final class Probe: NSView {
        var label = ""

        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            guard window != nil else { return }
            apply()
            DispatchQueue.main.async { [weak self] in
                MainActor.assumeIsolated { self?.apply() }
            }
        }

        /// The ancestor whose parent is the split view is the pane: it takes the label unless it has one.
        func apply() {
            var view: NSView = self
            while let parent = view.superview {
                if parent is NSSplitView {
                    if (view.accessibilityLabel() ?? "").isEmpty { view.setAccessibilityLabel(label) }
                    return
                }
                view = parent
            }
        }
    }

    func makeNSView(context _: Context) -> Probe {
        let probe = Probe()
        probe.label = label
        probe.setAccessibilityElement(false)
        return probe
    }

    func updateNSView(_ probe: Probe, context _: Context) {
        probe.label = label
        probe.apply()
    }
}

/// Names the window's content containers (the views that fill the window: the inspector's split view, the hosting view): the accessibility audit flags an
/// unnamed group, and SwiftUI has no modifier for the AppKit view that hosts the whole window.
private struct WindowContainerLabel: NSViewRepresentable {
    let label: String
    /// What changes the window's containers: the Thread, the inspector and a sheet. SwiftUI rebuilds its accessibility
    /// containers when one opens, and the new ones are unnamed, so a change relabels once, on the next turn of the run
    /// loop (after SwiftUI has built them) and once after the opening motion. No polling timer walks the view tree (WIN-07).
    let layout: [Bool]

    final class Anchor: NSView {
        var label = ""
        var layout: [Bool] = []

        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            guard window != nil else { return }
            apply()
            applySoon()
        }

        /// Once when SwiftUI has built the new containers, and once more after a sheet's or column's opening motion.
        func applySoon() {
            DispatchQueue.main.async { [weak self] in
                MainActor.assumeIsolated { self?.apply() }
            }
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.5) { [weak self] in
                MainActor.assumeIsolated { self?.apply() }
            }
        }

        func apply() {
            guard let content = window?.contentView else { return }
            // The window-size containers take the window's label. So do the unnamed full-height panes inside them (the
            // split view's content, Thread and inspector columns): the audit flags each as an unnamed group.
            var views = [content]
            while let next = views.popLast() {
                if next === content || next.frame.size == content.frame.size {
                    if next.accessibilityLabel() != label { next.setAccessibilityLabel(label) }
                } else if (next.accessibilityLabel() ?? "").isEmpty, next.frame.height >= content.frame.height * 0.8 {
                    next.setAccessibilityLabel(label)
                }
                // A pane can sit a little shorter than the window (under the toolbar), so keep looking through tall views.
                if next.frame.height >= content.frame.height * 0.8 { views.append(contentsOf: next.subviews) }
            }
        }
    }

    func makeNSView(context: Context) -> Anchor { Anchor() }

    func updateNSView(_ view: Anchor, context: Context) {
        let changed = view.label != label || view.layout != layout
        view.label = label
        view.layout = layout
        if changed {
            view.apply()
            view.applySoon()
        }
    }
}
