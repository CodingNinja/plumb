import AppKit
import Observation
import PlumbClient
import PlumbDesign
import SwiftUI

// dw-02: what Plumb watches for on a decision page ("Is it still true?"). decisions/dw-02-watches-ui.md has the rules.

/// Writes a decision's watches (switch one on or off, add one's own) and keeps what the page shows honest while the
/// daemon catches up. A switch is in the ledger at once; the hits follow when the next check finishes, so the row says
/// "Checking…" from the switch until the page reads the decision again after the next index pass (the list's reload),
/// or until a minute has passed. Nothing jumps without a reason on screen.
@MainActor
@Observable
final class DecisionWatchModel {
    /// What the last failed change was, so Try Again repeats exactly that intent (same idempotency key).
    struct Failure: Equatable {
        enum Intent: Equatable {
            case toggle(watchID: String, on: Bool)
            case add(phrase: String)
        }

        let key: String
        let intent: Intent
        let meta: WriteMeta
        let reloads: Int
    }

    /// A person's own watches per decision (the protocol cap, `DecisionWatchLimits`).
    static let ownLimit = 8
    /// Longest and shortest phrase the daemon accepts.
    static let phraseRange = 2 ... 200
    /// How long "Checking…" waits for the next check before the row shows what it has.
    static let checkingLimit: Duration = .seconds(60)

    typealias Read = @Sendable (_ key: String) async throws -> DecisionsGetResult

    /// Watch id to the list reload count when it was changed: "Checking…" until a newer read arrives.
    private(set) var checking: [String: Int] = [:]
    /// The watches as the page last read them after a change, by decision key, until the page reads again.
    private(set) var latest: [String: [DecisionWatch]] = [:]
    /// Watch ids with a change in flight (their switch is disabled for that moment).
    private(set) var busy: Set<String> = []
    /// Decision keys with an add in flight.
    private(set) var adding: Set<String> = []
    private(set) var failure: Failure?
    private(set) var failureText: LocalizedStringResource?

    @ObservationIgnored private let repoID: String
    @ObservationIgnored private let backend: any ShellBackend
    @ObservationIgnored private let writeMeta: WriteMetaFactory
    @ObservationIgnored private let read: Read
    @ObservationIgnored private var expiry: Task<Void, Never>?

    init(repoID: String, backend: any ShellBackend, writeMeta: WriteMetaFactory, read: @escaping Read) {
        self.repoID = repoID
        self.backend = backend
        self.writeMeta = writeMeta
        self.read = read
    }

    /// The watches to show for `key`: what the page read after the person's last change if that is newer than the
    /// page's own read, else the page's.
    func watches(for key: String, from result: DecisionsGetResult?) -> [DecisionWatch]? {
        latest[key] ?? result?.watches
    }

    /// The document at a repository-relative `path`, for a link in the decision's text. Nil when it is not indexed.
    func documentUID(forPath path: String) async -> String? {
        let scope = Scope(repoID: repoID, kind: .default)
        let page = try? await backend.documentsList(DocumentsListParams(scope: scope, pathPrefix: path, limit: 20))
        return page?.items.first { $0.path == path }?.docUID
    }

    func isChecking(_ id: String) -> Bool { checking[id] != nil }

    func isBusy(_ id: String) -> Bool { busy.contains(id) }

    func failure(for key: String) -> Failure? { failure?.key == key ? failure : nil }

    // MARK: Changes

    /// Switches a watch of decision `key` on or off.
    func set(key: String, watchID: String, on: Bool, base: [DecisionWatch], reloads: Int) async {
        await run(Failure(key: key, intent: .toggle(watchID: watchID, on: on), meta: writeMeta.newWrite(repoID: repoID), reloads: reloads), base: base)
    }

    /// Adds a watch of the person's own from a phrase. True when it was added.
    @discardableResult
    func add(key: String, phrase: String, base: [DecisionWatch], reloads: Int) async -> Bool {
        let phrase = phrase.trimmingCharacters(in: .whitespacesAndNewlines)
        guard Self.phraseRange.contains(phrase.count) else { return false }
        return await run(Failure(key: key, intent: .add(phrase: phrase), meta: writeMeta.newWrite(repoID: repoID), reloads: reloads), base: base)
    }

    /// Repeats the failed change with the same idempotency key.
    func retry(base: [DecisionWatch], reloads: Int) async {
        guard let failed = failure else { return }
        var again = failed
        again = Failure(key: failed.key, intent: failed.intent, meta: failed.meta, reloads: reloads)
        await run(again, base: base)
    }

    @discardableResult
    private func run(_ change: Failure, base: [DecisionWatch]) async -> Bool {
        failure = nil
        failureText = nil
        let params: DecisionsSetWatchParams
        let flight: String
        switch change.intent {
        case let .toggle(watchID, on):
            params = DecisionsSetWatchParams(repoID: repoID, key: change.key, watchID: watchID, on: on, meta: change.meta)
            flight = watchID
        case let .add(phrase):
            params = DecisionsSetWatchParams(repoID: repoID, key: change.key, phrase: phrase, on: true, meta: change.meta)
            flight = change.key
        }
        if case .add = change.intent { adding.insert(flight) } else { busy.insert(flight) }
        defer { if case .add = change.intent { adding.remove(flight) } else { busy.remove(flight) } }
        do {
            let result = try await backend.decisionsSetWatch(params)
            var shown = base.filter { $0.id != result.watch.id }
            if let at = base.firstIndex(where: { $0.id == result.watch.id }) { shown.insert(result.watch, at: at) } else { shown.append(result.watch) }
            latest[change.key] = shown
            if result.watch.on { checking[result.watch.id] = change.reloads }
            armExpiry()
            announce(result.watch)
            if let fresh = try? await read(change.key) { latest[change.key] = fresh.watches }
            return true
        } catch is CancellationError {
            return false
        } catch {
            let shellError = ShellError(client: error)
            failure = change
            failureText = shellError.copy
            return false
        }
    }

    // MARK: Catching up

    /// The page read the decision again at list reload `reloads`: what it read is newer than anything held here, and a
    /// switch made before this reload has been checked.
    func adopt(reloads: Int) {
        latest = [:]
        checking = checking.filter { $0.value >= reloads }
    }

    private func armExpiry() {
        expiry?.cancel()
        expiry = Task { [weak self] in
            try? await Task.sleep(for: Self.checkingLimit)
            guard !Task.isCancelled else { return }
            self?.checking = [:]
        }
    }

    private func announce(_ watch: DecisionWatch) {
        let key = watch.on ? "decision.watch.announce.on" : "decision.watch.announce.off"
        AccessibilityNotification.Announcement(KnowledgeText.w(key, watch.on ? "Switched on. Checking…" : "Switched off.")).post()
    }
}

// MARK: - The section

/// "Is it still true?" content below the health line: one sentence on what is watched, a row per watch, and the field
/// for the person's own.
struct DecisionWatchesView: View {
    let row: DecisionRow
    let result: DecisionsGetResult?
    let reloads: Int
    let model: DecisionWatchModel?
    let actions: KnowledgeActions

    private var watches: [DecisionWatch]? {
        guard let model else { return result?.watches }
        return model.watches(for: row.key, from: result)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            if let watches {
                if watches.isEmpty {
                    Text(ShellText.knowledge(row.status == "accepted" ? "decision.watches.none" : "decision.watches.notAgreed"))
                        .font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                } else {
                    ForEach(watches, id: \.id) { watch in
                        DecisionWatchRow(
                            watch: watch, checking: model?.isChecking(watch.id) ?? false, locked: model == nil || model?.isBusy(watch.id) == true,
                            actions: actions
                        ) { on in
                            guard let model else { return }
                            Task { await model.set(key: row.key, watchID: watch.id, on: on, base: watches, reloads: reloads) }
                        }
                    }
                }
                failureNote(watches)
                if let model { addField(model, watches) }
                Text(verbatim: KnowledgeText.w("decision.watches.help", "Plumb tells you if any of these turn up in the project\u{2019}s documents or code."))
                    .font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
            }
        }
    }

    @ViewBuilder private func failureNote(_ watches: [DecisionWatch]) -> some View {
        if let model, model.failure(for: row.key) != nil, let text = model.failureText {
            HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                Image(systemName: "exclamationmark.triangle").foregroundStyle(Color.ds.signalWatch).accessibilityHidden(true)
                Text(text).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                Button { Task { await model.retry(base: watches, reloads: reloads) } } label: { Text(ShellText.knowledge("knowledge.retry")) }
            }
            .accessibilityElement(children: .contain)
        }
    }

    private func addField(_ model: DecisionWatchModel, _ watches: [DecisionWatch]) -> some View {
        let own = watches.filter { $0.source == .person }.count
        return AddWatchField(
            full: own >= DecisionWatchModel.ownLimit, busy: model.adding.contains(row.key)
        ) { phrase in
            await model.add(key: row.key, phrase: phrase, base: watches, reloads: reloads)
        }
    }
}

/// One watch: what it does in words, who made it, its switch, and where it found something.
private struct DecisionWatchRow: View {
    let watch: DecisionWatch
    let checking: Bool
    let locked: Bool
    let actions: KnowledgeActions
    let setOn: (Bool) -> Void
    @State private var expanded = false

    private var sourceWords: String {
        watch.source == .person
            ? KnowledgeText.w("decision.watch.person", "Added by you")
            : KnowledgeText.w("decision.watch.suggested", "Suggested by Plumb")
    }

    private var sourceHelp: String {
        watch.source == .person
            ? KnowledgeText.w("decision.watch.person.help", "You added this watch. Switch it off to stop it.")
            : KnowledgeText.w("decision.watch.suggested.help", "Plumb suggested this from an option the decision turned down. It is on by itself; switch it off if it is not useful.")
    }

    /// Package, import and file-path watches look at code too; word watches look at documents only.
    private var checksCode: Bool { watch.kind != "keyword" }

    private var checksWords: String {
        checksCode ? KnowledgeText.w("decision.watch.checks.code", "Checks code and documents") : KnowledgeText.w("decision.watch.checks.docs", "Checks documents")
    }

    private var checksHelp: String {
        checksCode
            ? KnowledgeText.w("decision.watch.checks.code.help", "This watch looks at the code (which packages and files it uses) as well as the project's documents.")
            : KnowledgeText.w("decision.watch.checks.docs.help", "This watch looks for your words in the project's documents. It does not look in code.")
    }

    private var hasHits: Bool { watch.on && watch.hitCount > 0 && !checking }

    private var found: String {
        String(localized: ShellText.knowledge("decision.watch.found \(watch.hitCount)"))
    }

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            HStack(alignment: .firstTextBaseline, spacing: DS.Space.m) {
                VStack(alignment: .leading, spacing: DS.Space.xxs) {
                    Text(verbatim: watch.text).font(Font.ds.body).fixedSize(horizontal: false, vertical: true)
                    HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                        Text(verbatim: sourceWords).help(sourceHelp)
                        Text(verbatim: checksWords).help(checksHelp)
                        status
                    }
                    .font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                }
                .accessibilityElement(children: .combine)
                Spacer(minLength: DS.Space.m)
                Toggle(isOn: Binding(get: { watch.on }, set: { setOn($0) })) {
                    Text(verbatim: watch.text)
                }
                .labelsHidden()
                .toggleStyle(.switch)
                .disabled(locked)
                .help(KnowledgeText.w("decision.watch.switch.help", "Switch this watch on or off. When it is on, Plumb tells you if it finds this in the project."))
                .accessibilityLabel(Text(verbatim: watch.text))
                .accessibilityHint(Text(verbatim: KnowledgeText.w("decision.watch.switch.hint", "Switches this watch on or off.")))
            }
            if hasHits {
                DisclosureGroup(isExpanded: $expanded) {
                    VStack(alignment: .leading, spacing: DS.Space.xs) {
                        ForEach(Array(watch.hits.enumerated()), id: \.offset) { _, hit in WatchHitRow(hit: hit, actions: actions) }
                        if watch.hitCount > Int64(watch.hits.count) {
                            Text(ShellText.knowledge("knowledge.tripwire.more \(watch.hitCount - Int64(watch.hits.count))"))
                                .font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
                        }
                    }
                    .padding(.top, DS.Space.xs)
                } label: {
                    HStack(spacing: DS.Space.xsPlus) {
                        Image(systemName: "exclamationmark.triangle").foregroundStyle(Color.ds.signalWatch).accessibilityHidden(true)
                        Text(verbatim: found).font(Font.ds.callout)
                    }
                    .help(KnowledgeText.w("decision.watch.found.help", "Plumb found this in the files listed here. Open one to see the line."))
                }
                .accessibilityHint(Text(verbatim: KnowledgeText.w("decision.watch.found.hint", "Shows or hides where it was found.")))
            }
        }
        .padding(.vertical, DS.Space.xxs)
    }

    /// What the watch is doing now: checking, off, or nothing found. Where it found something is the disclosure below.
    @ViewBuilder private var status: some View {
        if checking {
            Label { Text(HealthPhrase.checking.title) } icon: { Image(systemName: HealthPhrase.checking.symbol) }
                .help(Text(HealthPhrase.checking.tooltip))
        } else if !watch.on {
            Label { Text(verbatim: KnowledgeText.w("decision.watch.off", "Switched off")) } icon: { Image(systemName: "pause.circle") }
                .help(KnowledgeText.w("decision.watch.off.help", "Plumb is not watching for this. Switch it on to start."))
        } else if watch.hitCount == 0 {
            Label { Text(verbatim: KnowledgeText.w("decision.watch.clear", "Nothing found")) } icon: { Image(systemName: "checkmark.circle") }
                .help(KnowledgeText.w("decision.watch.clear.help", "Not found in the documents or code Plumb has read."))
        }
    }
}

/// A place a watch matched: the file and line (a link when it can be opened) and the words around it.
private struct WatchHitRow: View {
    let hit: TripwireHit
    let actions: KnowledgeActions

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            let place = KnowledgeText.place(path: hit.path, line: hit.line)
            if actions.canOpenSource(docUID: nil, path: hit.path, line: hit.line) {
                Button { actions.openSource(docUID: nil, path: hit.path, line: hit.line) } label: { Text(verbatim: place).font(Font.ds.codeUI) }
                    .buttonStyle(.link)
                    .help(Text(ShellText.knowledge("knowledge.tripwire.open.help")))
            } else {
                Text(verbatim: place).font(Font.ds.codeUI)
            }
            if let excerpt = hit.excerpt, !excerpt.isEmpty {
                Text(verbatim: "\u{201C}\(excerpt)\u{201D}").font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary).lineLimit(2)
            }
            if let since = WatchHitSince(hit) {
                Text(verbatim: since.words).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
                    .help(since.help)
                    .accessibilityHint(Text(verbatim: since.help))
            }
        }
        .padding(.leading, DS.Space.l)
    }
}

/// dg-02: when the matching text appeared, relative to the decision (decisions/dg-02-after-decision.md). Only text added
/// after the decision counts; a hit that could not be checked says so instead of being hidden. A value this build does
/// not know shows nothing (the hit is shown as before).
struct WatchHitSince {
    let words: String
    let help: String

    init?(_ hit: TripwireHit, now: Date = .now, calendar: Calendar = .current) {
        switch hit.since {
        case "after":
            if let at = hit.addedAt {
                let sameYear = calendar.isDate(at, equalTo: now, toGranularity: .year)
                let day = at.formatted(sameYear ? .dateTime.day().month(.abbreviated) : .dateTime.day().month(.abbreviated).year())
                words = String(format: KnowledgeText.w("decision.watch.since.afterOn", "Added on %@, after this decision"), day)
            } else {
                words = KnowledgeText.w("decision.watch.since.after", "Added after this decision")
            }
            help = KnowledgeText.w("decision.watch.since.after.help", "This text was written after the decision was made, so it may mean the decision no longer holds. Text that was already there when the decision was made is not counted.")
        case "uncommitted":
            words = KnowledgeText.w("decision.watch.since.uncommitted", "In changes not committed yet, after this decision")
            help = KnowledgeText.w("decision.watch.since.uncommitted.help", "This text was added after the decision, in changes on this Mac that are not committed to the project yet.")
        case "unchecked":
            words = KnowledgeText.w("decision.watch.since.unchecked", "Not checked against the decision date yet")
            help = KnowledgeText.w("decision.watch.since.unchecked.help", "Plumb has not read enough of the project's history to tell whether this was already there when the decision was made. It counts until Plumb can check.")
        case "undated":
            words = KnowledgeText.w("decision.watch.since.undated", "Decision date not known")
            help = KnowledgeText.w("decision.watch.since.undated.help", "Plumb doesn't know when this decision was made, so this counts wherever it appears. Give the decision record a date to count only newer text.")
        default:
            return nil
        }
    }
}

/// "Add your own…": a short field, "Tell me if … appears". Return adds it. At 8 of the person's own it says so and stops.
private struct AddWatchField: View {
    let full: Bool
    let busy: Bool
    let add: (String) async -> Bool
    @State private var text = ""

    private var valid: Bool { DecisionWatchModel.phraseRange.contains(text.trimmingCharacters(in: .whitespacesAndNewlines).count) }

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            HStack(spacing: DS.Space.s) {
                Image(systemName: "plus.circle").foregroundStyle(Color.ds.labelTertiary).accessibilityHidden(true)
                TextField(text: $text, prompt: Text(verbatim: KnowledgeText.w("decision.watch.add.inline", "Add your own\u{2026}"))) {
                    Text(ShellText.knowledge("decision.watch.add.title"))
                }
                .textFieldStyle(.plain)
                .font(Font.ds.body)
                .disabled(full || busy)
                .onSubmit(submit)
                .onChange(of: text) { _, new in
                    if new.count > DecisionWatchModel.phraseRange.upperBound { text = String(new.prefix(DecisionWatchModel.phraseRange.upperBound)) }
                }
                .help(KnowledgeText.w("decision.watch.add.help", "Type a word or phrase, such as \u{201C}redis\u{201D}. Plumb will tell you if it turns up in the project's documents."))
                .accessibilityHint(Text(verbatim: KnowledgeText.w("decision.watch.add.hint", "Type a word or phrase, then press Return to add it.")))
                if valid {
                    Button(action: submit) { Text(ShellText.knowledge("decision.watch.add.button")) }
                        .buttonStyle(.link)
                        .disabled(full || busy)
                }
                if busy { ProgressView().controlSize(.small) }
            }
            .padding(.vertical, DS.Space.xs)
            if full {
                Text(String(format: KnowledgeText.w("decision.watch.add.full", "You can add up to %lld of your own for each decision. Switch one off to make room."), Int64(DecisionWatchModel.ownLimit)))
                    .font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
            }
        }
    }

    private func submit() {
        guard valid, !full, !busy else { return }
        let phrase = text
        Task { if await add(phrase) { text = "" } }
    }
}
