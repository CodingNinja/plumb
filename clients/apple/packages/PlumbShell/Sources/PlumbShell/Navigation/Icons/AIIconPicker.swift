import Foundation
import PlumbClient

/// The on-device model's pick of a system's icon (the M9 conformance of `SystemIconPicking`). It never sees the whole
/// list: the keyword matcher shortlists the best few, the model picks one of those, and anything else it says is
/// ignored. Nil (AI off, model not ready, no answer in time, an answer outside the shortlist) lets the store fall back
/// to the keyword pick, so a model that is unavailable changes nothing.
public final class AIIconPicker: SystemIconPicking, @unchecked Sendable {
    private let source: any AIReadingSource
    private let waits: [Duration]
    private let lock = NSLock()
    /// Set when the model could not help (off, not ready, no answer): the rest of the list is not asked for a while.
    private var pausedUntil: Date?

    public init(source: any AIReadingSource, waits: [Duration] = [.seconds(2), .seconds(4), .seconds(8)]) {
        self.source = source
        self.waits = waits
    }

    public func pick(_ input: SystemIconInput, from symbols: [CuratedSymbol]) async -> CuratedSymbol.ID? {
        guard !input.repoID.isEmpty, !isPaused else { return nil }
        let shortlist = KeywordSymbolMatcher().ranked(input, from: symbols).prefix(12).map(\.symbol)
        // Too little to go on: the generic symbol is the honest answer, and a model cannot improve on it.
        guard shortlist.count >= 2 else { return nil }
        let subject = AISubject(kind: "area", id: input.folders.first ?? input.key)
        let question = Self.question(for: input, shortlist: shortlist)
        let ids = Set(shortlist.map(\.id))
        do {
            let asked = try await source.aiRequest(AiRequestParams(
                repoID: input.repoID, task: .answerCite, subject: subject, question: question, priority: .visible))
            guard asked.ai.available else { pause(); return nil }
            if let id = Self.choice(in: asked.result, among: ids) { return id }
            guard asked.route == .queued else { pause(); return nil }
            for wait in waits {
                try await Task.sleep(for: wait)
                let got = try await source.aiResultsGet(AiResultsGetParams(repoID: input.repoID, subject: subject))
                if let id = Self.choice(in: got.results.first { $0.task == .answerCite }, among: ids) { return id }
            }
        } catch {}
        pause()
        return nil
    }

    static func question(for input: SystemIconInput, shortlist: [CuratedSymbol]) -> String {
        let options = shortlist.map { "\($0.id) (\($0.plainName))" }.joined(separator: ", ")
        let summary = input.summary.isEmpty ? "" : " Summary: \(input.summary)."
        return "Pick the one icon that best stands for the system \"\(input.title)\".\(summary) "
            + "Answer with only the icon name, exactly as written, from: \(options)."
    }

    /// The first word of the answer that is one of the shortlisted symbol names.
    static func choice(in result: AISubjectResult?, among ids: Set<String>) -> CuratedSymbol.ID? {
        guard let sentences = result?.output?.answer?.sentences else { return nil }
        for sentence in sentences {
            let tokens = sentence.text.split { !($0.isLetter || $0.isNumber || $0 == ".") }
                .map { $0.trimmingCharacters(in: CharacterSet(charactersIn: ".")) }
            if let hit = tokens.first(where: { ids.contains($0) }) { return hit }
        }
        return nil
    }

    private var isPaused: Bool {
        lock.lock(); defer { lock.unlock() }
        if let until = pausedUntil, until > Date() { return true }
        pausedUntil = nil
        return false
    }

    private func pause() {
        lock.lock(); defer { lock.unlock() }
        pausedUntil = Date().addingTimeInterval(300)
    }
}
