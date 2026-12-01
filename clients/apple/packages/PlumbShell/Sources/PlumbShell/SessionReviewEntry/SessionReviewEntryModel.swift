import Foundation
import Observation
import PlumbClient

/// What the picker needs besides Session review's own calls: the recent Claude Code session files of a repository.
/// A protocol of its own so a backend without it still compiles, and tests can stand in.
public protocol SessionDiscoveryBackend: Sendable {
    func sessionsDiscover(_ params: SessionsDiscoverParams) async throws -> SessionsDiscoverResult
}

/// How a person gets into Session review (APP_DESIGN 4.5.22): Repository › Review Agent Session…, a `.jsonl` dropped
/// on the window, or the Review button of a session on the Agents page. It owns the picker and the review that
/// follows; the review itself is `SessionReviewModel`.
@MainActor
@Observable
final class SessionReviewEntryModel {
    enum Listing {
        case loading
        /// "Find recent Claude Code sessions" is off for this repository: nothing was looked at.
        case off
        case none
        case ready([DiscoveredTranscript])
        case failed(ShellError)
    }

    enum Note: Equatable {
        /// The session the person asked for has no file Plumb can find.
        case sessionFileNotFound
    }

    struct Picker {
        var repoID: String
        var listing: Listing
        var note: Note?
    }

    enum Phase {
        case closed
        case picking(Picker)
        case reviewing(SessionReviewModel)
    }

    private(set) var phase: Phase = .closed

    @ObservationIgnored private let backend: Any
    @ObservationIgnored private let currentRepoID: @MainActor () -> String?
    @ObservationIgnored private var listTask: Task<Void, Never>?

    /// - Parameter currentRepoID: the repository the window shows; nil in "All repositories".
    init(backend: Any, currentRepoID: @escaping @MainActor () -> String?) {
        self.backend = backend
        self.currentRepoID = currentRepoID
    }

    // MARK: State

    var isPresented: Bool {
        get { if case .closed = phase { false } else { true } }
        set { if !newValue { close() } }
    }

    /// The review on screen, if the person has picked a session.
    var review: SessionReviewModel? {
        if case let .reviewing(model) = phase { model } else { nil }
    }

    /// Review Agent Session… needs one repository to put the session in.
    var canStart: Bool { currentRepoID() != nil }

    // MARK: Entry points

    /// Repository › Review Agent Session…: the picker over the repository's recent sessions (when the setting is on).
    func begin() {
        guard let repoID = currentRepoID() else { return }
        beginPicking(repoID: repoID, sessionID: nil)
    }

    /// The Review button of a session on the Agents page: its transcript file when Plumb can find it, else the picker
    /// says it could not and asks for the file.
    func begin(sessionID: String, repoID: String) {
        beginPicking(repoID: repoID, sessionID: sessionID)
    }

    /// A file the person chose in the file panel or that was dropped.
    func open(path: String, repoID: String? = nil) {
        guard let repoID = repoID ?? pickerRepoID ?? currentRepoID() else { return }
        listTask?.cancel()
        phase = .reviewing(SessionReviewModel(source: .file(path: path, repoID: repoID), backend: backend))
    }

    /// A drop on the window. True when it was one session file Plumb can review.
    func drop(_ urls: [URL]) -> Bool {
        guard Self.acceptsDrop(urls), let repoID = currentRepoID(), let url = urls.first else { return false }
        open(path: url.path, repoID: repoID)
        return true
    }

    /// Why a session-file drop was refused, in plain words (nil when it is not refused for want of a repository).
    func dropRefusal(_ urls: [URL]) -> String? {
        Self.acceptsDrop(urls) && currentRepoID() == nil ? SessionReviewEntryText.dropNeedsRepo : nil
    }

    func close() {
        listTask?.cancel()
        phase = .closed
    }

    /// Exactly one file, and a `.jsonl` one: Claude Code's session files.
    static func acceptsDrop(_ urls: [URL]) -> Bool {
        urls.count == 1 && urls[0].isFileURL && urls[0].pathExtension.lowercased() == "jsonl"
    }

    /// Claude Code names a session's file after the session's own id.
    static func sessionID(ofFile path: String) -> String {
        URL(fileURLWithPath: path).deletingPathExtension().lastPathComponent
    }

    // MARK: Listing

    func reload() {
        guard case let .picking(picker) = phase else { return }
        beginPicking(repoID: picker.repoID, sessionID: nil, note: picker.note)
    }

    private var pickerRepoID: String? {
        if case let .picking(picker) = phase { picker.repoID } else { nil }
    }

    private func beginPicking(repoID: String, sessionID: String?, note: Note? = nil) {
        listTask?.cancel()
        phase = .picking(Picker(repoID: repoID, listing: .loading, note: note))
        listTask = Task { [weak self] in
            guard let self else { return }
            let listing = await discover(repoID: repoID)
            guard !Task.isCancelled else { return }
            if let sessionID, case let .ready(files) = listing,
               let match = files.first(where: { Self.sessionID(ofFile: $0.path) == sessionID }) {
                open(path: match.path, repoID: repoID)
                return
            }
            let shown = sessionID == nil ? note : .sessionFileNotFound
            phase = .picking(Picker(repoID: repoID, listing: listing, note: shown))
        }
    }

    private func discover(repoID: String) async -> Listing {
        guard let backend = backend as? any SessionDiscoveryBackend else { return .off }
        do {
            let result = try await backend.sessionsDiscover(SessionsDiscoverParams(repoID: repoID, meta: WriteMetaFactory().read(nil)))
            guard result.enabled else { return .off }
            return result.files.isEmpty ? .none : .ready(result.files)
        } catch is CancellationError {
            return .loading
        } catch let error as ShellError {
            return .failed(error)
        } catch {
            return .failed(ShellError(client: error))
        }
    }

    // MARK: Commands inside the review

    var canExplain: Bool { review?.canExplain ?? false }
    var canGoPrevious: Bool { review?.canGoPrevious ?? false }
    var canGoNext: Bool { review?.canGoNext ?? false }

    func explain() {
        guard let review, review.canExplain else { return }
        Task { await review.explain() }
    }

    func goPrevious() { review?.goPrevious() }
    func goNext() { review?.goNext() }
}
