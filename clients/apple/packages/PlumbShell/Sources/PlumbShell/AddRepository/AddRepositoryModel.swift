import Foundation
import Observation
import PlumbClient

/// Why adding a folder did not work, in the person's terms. Each kind has one sentence (AddRepository.xcstrings) and
/// one way on: pick another folder, or try the same one again.
public struct AddRepositoryFailure: Equatable, Sendable {
    public enum Kind: Equatable, Sendable {
        /// The folder is not a git repository.
        case notARepository
        /// The folder is gone, or is a file.
        case notAFolder
        /// macOS won't let Plumb read it.
        case noAccess
        /// Plumb's background service did not answer; asking again may work.
        case notRunning
        /// This version of the service can't add repositories at all (older, or the demo).
        case cannotAdd
        /// Anything else the service refused.
        case other
    }

    public var kind: Kind
    /// The folder's name, for the sentence ("Couldn't add “notes”").
    public var folderName: String
    public var folderPath: String

    /// Asking again may work: the service was away, or gave a reason we can't name.
    public var canTryAgain: Bool { kind == .notRunning || kind == .other }
    /// Choosing a different folder is the way on (every kind but "can't add at all" and "service away").
    public var canChooseAnother: Bool { kind != .cannotAdd }

    public init(kind: Kind, folderName: String, folderPath: String) {
        self.kind = kind
        self.folderName = folderName
        self.folderPath = folderPath
    }

    /// Maps what the service (or the connection) said to a kind.
    static func kind(for error: ShellError) -> Kind {
        let key = error.messageKey
        if key == "error.repos.add.not_a_folder" { return .notAFolder }
        if key.contains("not_a_repository") || key.contains("not_a_git") { return .notARepository }
        if error.plumbCode == .forbidden || key.contains("permission") || key.contains("access_denied") { return .noAccess }
        if error.isMethodNotFound || key == ShellError.ClientKey.protocolFault { return .cannotAdd }
        if error.plumbCode == .unavailable, key == "error.unavailable", !error.retryable { return .cannotAdd }
        if key == ShellError.ClientKey.connectionLost || error.plumbCode == .unavailable { return .notRunning }
        return .other
    }
}

/// Where the flow is. `idle` means nothing is on screen.
public enum AddRepositoryState: Equatable, Sendable {
    case idle
    /// The folder is chosen and the service is registering it.
    case adding(folderName: String)
    case failed(AddRepositoryFailure)
}

/// Chooses a folder: the Open panel in the app, a canned answer in tests. Nil means the person cancelled.
public protocol FolderChoosing: Sendable {
    @MainActor func chooseFolder() async -> URL?
}

/// The one Add Repository action every entry point shares (File menu, welcome pane, sidebar switcher, menu bar):
/// choose a folder, ask the service to register it, then open it. Failures are kept as a state the sheet shows
/// with their next step (CLAUDE.md: every state says what is happening).
@MainActor
@Observable
public final class AddRepositoryModel {
    public private(set) var state: AddRepositoryState = .idle
    /// Called whenever `state` changes, so the host can show or dismiss the sheet.
    @ObservationIgnored public var stateDidChange: (@MainActor (AddRepositoryState) -> Void)?

    @ObservationIgnored private let adder: any RepositoryAdding
    @ObservationIgnored private let chooser: any FolderChoosing
    @ObservationIgnored private let writeMeta: WriteMetaFactory
    /// Where to show the repository once it is added; set by `begin`.
    @ObservationIgnored private var opening: (@MainActor (String) -> Void)?
    /// The intent being retried: Try Again resends these same params, so the same idempotency key (AM1 5.4).
    @ObservationIgnored private var attempt: (folder: URL, params: ReposAddParams)?
    /// Folders still to add after the current one (several dropped at once): each is added in turn.
    @ObservationIgnored private var queue: [URL] = []
    /// True once this run has shown a repository: only the first folder opens, the rest appear in the switcher.
    @ObservationIgnored private var hasOpened = false

    public init(adder: any RepositoryAdding, chooser: any FolderChoosing, writeMeta: WriteMetaFactory = WriteMetaFactory()) {
        self.adder = adder
        self.chooser = chooser
        self.writeMeta = writeMeta
    }

    /// True while a folder is being registered: a second request waits for it.
    public var isBusy: Bool {
        if case .adding = state { return true }
        return false
    }

    /// Asks for a folder, adds it and opens it with `opening(repoID)`. Does nothing while an add is running.
    public func begin(opening: (@MainActor (String) -> Void)?) async {
        guard !isBusy else { return }
        self.opening = opening
        hasOpened = false
        await chooseAndAdd()
    }

    /// Adds dropped folders without the Open panel, one after another; the first one opens, the rest appear in the
    /// repository switcher. Does nothing while an add is running (use `enqueue` for that).
    public func add(folders: [URL], opening: (@MainActor (String) -> Void)?) async {
        guard !isBusy, let first = folders.first else { return }
        self.opening = opening
        hasOpened = false
        queue = Array(folders.dropFirst())
        await start(first)
    }

    /// True while folders wait behind the one being added.
    public var hasPending: Bool { !queue.isEmpty }

    /// More folders arrived while an add is running (or waiting on a failure): they join the queue.
    public func enqueue(_ folders: [URL]) {
        queue.append(contentsOf: folders)
    }

    /// The failure sheet's "Choose Another Folder…".
    public func chooseAnother() async {
        guard case .failed = state else { return }
        await chooseAndAdd()
    }

    /// The failure sheet's "Try Again": the same folder, the same intent.
    public func tryAgain() async {
        guard case .failed = state, let attempt else { return }
        await send(attempt.folder, params: attempt.params)
    }

    /// The failure sheet's "Cancel".
    /// Folders waiting behind it are still added.
    public func dismiss() {
        guard !isBusy else { return }
        attempt = nil
        set(.idle)
        if !queue.isEmpty { Task { await continueQueue() } }
    }

    private func chooseAndAdd() async {
        // The panel is a sheet of its own: nothing of ours stays on screen behind it.
        set(.idle)
        guard let folder = await chooser.chooseFolder() else {
            await continueQueue()
            return
        }
        await start(folder)
    }

    /// A new intent for `folder`: its own idempotency key.
    private func start(_ folder: URL) async {
        let params = ReposAddParams(path: folder.standardizedFileURL.path, meta: writeMeta.newWrite())
        attempt = (folder, params)
        await send(folder, params: params)
    }

    private func continueQueue() async {
        guard !isBusy, !queue.isEmpty else { return }
        await start(queue.removeFirst())
    }

    private func send(_ folder: URL, params: ReposAddParams) async {
        let name = folder.lastPathComponent.isEmpty ? params.path : folder.lastPathComponent
        set(.adding(folderName: name))
        do {
            let result = try await adder.reposAdd(params)
            attempt = nil
            // Already added is not a problem: the person wanted to see it, so it opens just the same.
            set(.idle)
            if !hasOpened {
                hasOpened = true
                opening?(result.repoID)
            }
            await continueQueue()
        } catch is CancellationError {
            set(.idle)
        } catch {
            let shell = ShellError(client: error)
            set(.failed(AddRepositoryFailure(kind: AddRepositoryFailure.kind(for: shell), folderName: name, folderPath: params.path)))
        }
    }

    private func set(_ new: AddRepositoryState) {
        guard state != new else { return }
        state = new
        stateDidChange?(new)
    }
}
