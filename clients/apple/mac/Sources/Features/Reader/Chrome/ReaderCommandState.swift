import PlumbRender

/// The reasons Verify cannot start, each one a plain sentence with the next step (`Reader.xcstrings`, `verify.blocked.*`).
enum VerifyBlocker: String, Equatable {
    case notWatched, stillReading, pastVersion, deleted, tooLarge, emptyFile, problem

    var message: String {
        ReaderText.string("verify.blocked.\(key)")
    }

    private var key: String {
        switch self {
        case .notWatched: "notWatched"
        case .stillReading: "reading"
        case .pastVersion: "past"
        case .deleted: "deleted"
        case .tooLarge: "tooLarge"
        case .emptyFile: "empty"
        case .problem: "problem"
        }
    }
}

/// What every Reader command may look at, with no window or session in it: one value computed from the focused
/// window, so each command's enablement is a pure function the unit tests cover (APP_DESIGN 4.7, never-break rule 7:
/// a command is enabled only when it can act).
struct ReaderCommandState: Equatable {
    var readerState: ReaderState
    var mode: ReaderMode
    var availableModes: [ReaderMode]
    var archival: Bool
    var aiAvailable: Bool
    var hasSuccessor: Bool
    var canIncreaseTextSize: Bool
    var canDecreaseTextSize: Bool
    var isDefaultTextSize: Bool
    var pinCount: Int
    var hasDocument: Bool
    /// How many statements on the open page may no longer be true; zero until the checks have arrived.
    var atRiskStatements = 0
    /// The checks for the open page have arrived, so zero at-risk statements means none (not "not known yet").
    var statementsChecked = false

    /// A document the reader can show text of (the first page is in).
    var isReading: Bool {
        switch readerState {
        case .loaded, .deletedSinceIndex, .loading: hasDocument
        default: false
        }
    }

    private var isDeleted: Bool {
        if case .deletedSinceIndex = readerState {
            true
        } else {
            false
        }
    }

    func canSelect(_ mode: ReaderMode) -> Bool {
        guard hasDocument || readerState == .tooLarge else { return false }
        return availableModes.contains(mode)
    }

    /// Verify records a seal against the head commit: only for a loaded document read at the head (not a past commit).
    var canVerify: Bool { readerState == .loaded && !archival }
    /// Why Verify cannot start, or nil when it can: the Verify command always answers, so a person who chooses it
    /// while it cannot start is told why and what to do next (never a silent no-op).
    var verifyBlocker: VerifyBlocker? {
        guard !canVerify else { return nil }
        if archival { return .pastVersion }
        switch readerState {
        case .idle: return .notWatched
        case .loading: return .stillReading
        case .deletedSinceIndex: return .deleted
        case .tooLarge: return .tooLarge
        case .emptyFile: return .emptyFile
        case .error: return .problem
        case .loaded: return nil
        }
    }

    /// The claims lens, Technical/Editorial and wrapped code change the rendered text only.
    var canChangeRenderedText: Bool { mode == .rendered && isReading }
    var canToggleClaimsLens: Bool { canChangeRenderedText }
    var canToggleHypotheses: Bool { aiAvailable }
    var canStepPins: Bool { mode == .rendered && isReading && pinCount > 0 }
    var canShowImplementation: Bool { readerState == .loaded || isDeleted }
    var canOpenInEditor: Bool { hasDocument || readerState == .tooLarge || readerState == .emptyFile }
    /// The statements list opens only when there is something in it.
    var canShowStatements: Bool { isReading && atRiskStatements > 0 }
    var canGoToSuccessor: Bool { hasSuccessor }
    var canOpenInNewWindow: Bool { hasDocument || readerState != .idle }
    var canIncreaseText: Bool { isReading && mode == .rendered && canIncreaseTextSize }
    var canDecreaseText: Bool { isReading && mode == .rendered && canDecreaseTextSize }
    var canResetText: Bool { isReading && mode == .rendered && !isDefaultTextSize }
}

@MainActor
extension ReaderSession {
    /// The command state of this session; `pinCount` comes from the text view's gutter.
    func commandState(pinCount: Int, hasSuccessor: Bool) -> ReaderCommandState {
        ReaderCommandState(
            readerState: state,
            mode: effectiveMode,
            availableModes: availableModes,
            archival: context.archival,
            aiAvailable: aiAvailable,
            hasSuccessor: hasSuccessor,
            canIncreaseTextSize: canIncreaseTextSize,
            canDecreaseTextSize: canDecreaseTextSize,
            isDefaultTextSize: isDefaultTextSize,
            pinCount: pinCount,
            hasDocument: document != nil,
            atRiskStatements: atRiskStatementCount,
            statementsChecked: overlaysReady
        )
    }
}

/// The Reader's menu commands by registry id (`ShellCommandRegistry`, APP_DESIGN 4.7): which are enabled for a state,
/// and what each does to a window. The menu and the tests both go through here, so they cannot drift apart.
enum ReaderCommands {
    /// The ids this task owns, in menu order.
    static let ids = [
        "file.openInNewWindow",
        "view.reader.rendered", "view.reader.source", "view.reader.changes", "view.reader.claimsLens",
        "view.reader.wrapCode", "view.actualSize", "view.zoomIn", "view.zoomOut",
        "document.verify", "document.statements", "document.showImplementation", "document.openInEditor", "document.revealInFinder", "document.history", "document.goToSuccessor",
        "reader.nextPin", "reader.previousPin",
    ]

    static func isEnabled(_ id: String, _ state: ReaderCommandState) -> Bool {
        switch id {
        case "file.openInNewWindow": state.canOpenInNewWindow
        case "view.reader.rendered": state.canSelect(.rendered)
        case "view.reader.source": state.canSelect(.source)
        case "view.reader.changes": state.canSelect(.changesSinceVerified)
        case "view.reader.claimsLens": state.canToggleClaimsLens
        case "view.reader.wrapCode": state.canChangeRenderedText
        case "view.actualSize": state.canResetText
        case "view.zoomIn": state.canIncreaseText
        case "view.zoomOut": state.canDecreaseText
        // Always on in a reader window: when Verify cannot start, choosing it says why (`ReaderWindowModel.showVerify`).
        case "document.verify": true
        case "document.statements": state.canShowStatements
        case "document.showImplementation": state.canShowImplementation
        case "document.openInEditor": state.canOpenInEditor
        case "document.revealInFinder", "document.history": state.canOpenInEditor
        case "document.goToSuccessor": state.canGoToSuccessor
        case "reader.nextPin", "reader.previousPin": state.canStepPins
        default: false
        }
    }

    @MainActor
    static func perform(_ id: String, in model: ReaderWindowModel) {
        guard isEnabled(id, model.commandState) else { return }
        switch id {
        case "file.openInNewWindow": model.openInNewWindow()
        case "view.reader.rendered": model.setMode(.rendered)
        case "view.reader.source": model.setMode(.source)
        case "view.reader.changes": model.setMode(.changesSinceVerified)
        case "view.reader.claimsLens": model.toggleClaimsLens()
        case "view.reader.wrapCode": model.toggleWrapCode()
        case "view.actualSize": model.setTextSize(RenderContext.defaultBaseSize)
        case "view.zoomIn": model.setTextSize(model.session.baseSize + 1)
        case "view.zoomOut": model.setTextSize(model.session.baseSize - 1)
        case "document.verify": model.showVerify()
        case "document.statements": model.session.requestStatements()
        case "document.showImplementation": model.toggleThread()
        case "document.openInEditor": model.openInEditor()
        case "document.revealInFinder": model.revealInFinder()
        case "document.history": model.showHistory()
        case "document.goToSuccessor": model.goToSuccessor()
        case "reader.nextPin": model.nextPin()
        case "reader.previousPin": model.previousPin()
        default: break
        }
    }
}
