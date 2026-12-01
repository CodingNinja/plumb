import Foundation
import Observation
import PlumbClient
import PlumbDesign
import SwiftUI

/// The window's AI readings (APP_DESIGN §11.4 v1 surfaces): one `AIReadingModel` per task and subject, made the first
/// time a card, row, page or answer asks for it and kept while the window lives, so scrolling back or reopening a card
/// never asks plumbd twice. Nil in the environment (a preview, a fixture, a backend with no daemon) means every AI
/// surface is simply absent; with AI turned off in Settings nothing is asked and nothing is drawn.
@MainActor @Observable
public final class AIReadingStore {
    /// Whether AI is on for the whole app (`ai.enabled`), as plumbd last said; nil until read. Per-repository switches
    /// and an unavailable model are answered per request (`.off`), and the surfaces draw nothing for those either.
    public private(set) var enabled: Bool?

    @ObservationIgnored private let source: any AIReadingSource
    /// At most four `ai.request` calls run at once across the window; cards that scroll away leave the queue.
    @ObservationIgnored let throttle: AIRequestThrottle
    @ObservationIgnored private let readEnabled: (@Sendable () async -> Bool?)?
    @ObservationIgnored private var models: [String: AIReadingModel] = [:]
    @ObservationIgnored private var order: [String] = []
    @ObservationIgnored private var reading: Task<Void, Never>?
    /// The most models kept: a screenful of cards many times over; the oldest go first (they are cheap to make again,
    /// and plumbd keeps every answer).
    static let capacity = 400

    public init(source: any AIReadingSource, readEnabled: (@Sendable () async -> Bool?)? = nil) {
        self.throttle = AIRequestThrottle()
        self.source = ThrottledAISource(base: source, throttle: throttle)
        self.readEnabled = readEnabled
        if readEnabled == nil { enabled = true }
    }

    /// The store for a window over `backend`, or nil when no daemon is behind it.
    public convenience init?(backend: any ShellBackend) {
        guard let client = backend.aiClient else { return nil }
        self.init(source: client, readEnabled: {
            guard let state = try? await backend.settingsGet(SettingsGetParams(scope: .service)) else { return nil }
            return state.values.first(where: { $0.key == "ai.enabled" })?.value.bool ?? true
        })
    }

    /// The store for a reader window, over its own typed client.
    public convenience init(client: PlumbV1Client) {
        self.init(source: client, readEnabled: {
            guard let state = try? await client.settingsGet(SettingsGetParams(scope: .service)) else { return nil }
            return state.values.first(where: { $0.key == "ai.enabled" })?.value.bool ?? true
        })
    }

    /// Reads the app-wide switch again (each time a surface appears: Settings may have changed it). Cheap: one call,
    /// never two at once.
    public func refreshEnabled() {
        guard let readEnabled, reading == nil else { return }
        reading = Task { [weak self] in
            let value = await readEnabled()
            guard let self else { return }
            if let value { enabled = value }
            reading = nil
        }
    }

    /// The reading for `task` on `subject` in `repoID`, made once. Nil while AI is known to be off.
    public func model(repoID: String, task: AITask, subject: AISubject, question: String? = nil) -> AIReadingModel? {
        guard enabled != false else { return nil }
        let key = "\(repoID)\u{1F}\(task.rawValue)\u{1F}\(subject.kind):\(subject.id)"
        if let hit = models[key] { return hit }
        let made = AIReadingModel(source: source, repoID: repoID, task: task, subject: subject, question: question)
        models[key] = made
        order.append(key)
        if order.count > Self.capacity {
            let gone = order.removeFirst()
            models.removeValue(forKey: gone)?.stop()
        }
        return made
    }

    /// A document's one-line summary (`doc.summarize`, subject `doc:<uid>`).
    public func summary(repoID: String, docUID: String) -> AIReadingModel? {
        model(repoID: repoID, task: .docSummarize, subject: AISubject(kind: "doc", id: docUID))
    }

    /// "What changed and why" for one document in one commit (`change.explain`, subject `change:<uid>@<commit>`).
    public func change(repoID: String, docUID: String, commit: String) -> AIReadingModel? {
        model(repoID: repoID, task: .changeExplain, subject: AISubject(kind: "change", id: "\(docUID)@\(commit)"))
    }

    /// The Today briefing's overview paragraph for one repository (`answer.cite`, subject `briefing:default`).
    public func briefing(repoID: String) -> AIReadingModel? {
        model(repoID: repoID, task: .answerCite, subject: AISubject(kind: "briefing", id: "default"))
    }

    var count: Int { models.count }
}

extension EnvironmentValues {
    /// The window's AI readings; nil where there are none (previews, fixtures, AI-free hosts).
    @Entry public var aiReadings: AIReadingStore?
}

// MARK: - Hookups

/// A document's AI one-liner for a card or row. Quiet: it appears only when there is a summary to read (with its
/// Hypothesis tag and Why?); while one is being written, when AI is off and when there is nothing to say, the card is
/// exactly as it was (a grid of "Summarising…" lines would be noise; the reader's header says every state).
struct AIDocSummarySlot: View {
    let repoID: String?
    let docUID: String
    @Environment(\.aiReadings) private var store

    var body: some View {
        if let repoID, let model = store?.summary(repoID: repoID, docUID: docUID) {
            AIQuietReading(model: model) { AISummaryLine(model: model) }
        }
    }
}

/// "What changed and why" for one document in one commit. Says every state (writing, nothing, failed) because the
/// person asked for this change; with AI off or unavailable it draws nothing.
struct AIChangeExplanationSlot: View {
    let repoID: String?
    let docUID: String
    let commit: String
    /// Room around the explanation when it shows (none is taken when it does not).
    var insets = EdgeInsets()
    @Environment(\.aiReadings) private var store

    var body: some View {
        if let repoID, let model = store?.change(repoID: repoID, docUID: docUID, commit: commit) {
            AIOffHidden(model: model) {
                AIChangeExplanationView(model: model)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(insets)
            }
        }
    }
}

/// Shows `content` only once the reading is ready; until then it keeps the reading going without drawing anything.
struct AIQuietReading<Content: View>: View {
    let model: AIReadingModel
    @ViewBuilder var content: () -> Content

    var body: some View {
        if case .ready = model.state {
            content()
        } else {
            Color.clear.frame(width: 0, height: 0)
                .accessibilityHidden(true)
                .task { model.start() }
                .onDisappear { model.stop() }
        }
    }
}

/// Shows `content` unless AI turned out to be off or unavailable for this reading: then nothing at all (Settings ›
/// Intelligence is the one place that says why).
struct AIOffHidden<Content: View>: View {
    let model: AIReadingModel
    @ViewBuilder var content: () -> Content

    var body: some View {
        if case .off = model.state { EmptyView() } else { content() }
    }
}

/// Where a citation goes: a document opens in the reader, a file shows on its folder's page. A finding or a count the
/// briefing made has no page of its own, so nothing happens (its sentence already says what it is).
@MainActor
enum AIEvidenceOpening {
    static func open(_ ref: AIEvidenceRef, repoID: String, documentOpening: DocumentOpening?, openURL: OpenURLAction) {
        switch ref.kind {
        case let .document(uid, _):
            let request = DocumentOpening.Request(repoID: repoID, docUID: uid, path: "")
            if let documentOpening {
                documentOpening(request)
            } else {
                openURL(PlumbLink(target: .document(repoID: repoID, docUID: uid, anchor: nil)).url)
            }
        case let .file(path, _):
            openURL(PlumbLink(target: .folder(repoID: repoID, path: FolderPath.parent(of: path), select: path)).url)
        case .finding, .briefing, .other:
            break
        }
    }
}

/// The reader header's AI one-liner (m89-15): every state said in a short line (Summarising…, nothing to summarise,
/// Try Again), the summary tagged Hypothesis with Why?; nothing at all while AI is off or unavailable.
public struct AIReaderSummary: View {
    let store: AIReadingStore
    let repoID: String
    let docUID: String

    public init(store: AIReadingStore, repoID: String, docUID: String) {
        self.store = store
        self.repoID = repoID
        self.docUID = docUID
    }

    public var body: some View {
        if let model = store.summary(repoID: repoID, docUID: docUID) {
            AIOffHidden(model: model) {
                AISummaryLine(model: model)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.bottom, DS.Space.m)
            }
            .task { store.refreshEnabled() }
        }
    }
}
