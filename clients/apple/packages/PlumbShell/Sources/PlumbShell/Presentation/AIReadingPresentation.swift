import Foundation
import PlumbClient

/// Where an AI sentence's evidence points, so a citation can open its source.
public struct AIEvidenceRef: Hashable, Sendable {
    public enum Kind: Hashable, Sendable {
        /// `doc:<uid>#S<n>`: a sentence of a document.
        case document(uid: String, sentence: Int?)
        /// `file:<path>#L1-2`.
        case file(path: String, lines: String?)
        /// `finding:<fingerprint>`.
        case finding(fingerprint: String)
        /// `briefing:<field>#<n>`: a count the briefing made; nothing to open.
        case briefing
        case other
    }

    public var raw: String
    public var kind: Kind

    public init(raw: String) {
        self.raw = raw
        let (head, tail) = Self.split(raw, "#")
        let (scheme, rest) = Self.split(head, ":")
        let value = rest ?? ""
        switch scheme {
        case "doc": kind = .document(uid: value, sentence: tail.flatMap { Int($0.dropFirst()) })
        case "file": kind = .file(path: value, lines: tail.map { String($0.drop { $0 == "L" }) })
        case "finding": kind = .finding(fingerprint: value)
        case "briefing": kind = .briefing
        default: kind = .other
        }
    }

    /// Whether choosing the citation can take the person anywhere.
    public var isOpenable: Bool {
        switch kind {
        case .document, .file, .finding: true
        case .briefing, .other: false
        }
    }

    /// Plain words for the tooltip and VoiceOver.
    public func described(number: Int) -> String {
        switch kind {
        case .document: AIText.text("ai.cite.document \(number)")
        case let .file(path, _): AIText.text("ai.cite.file \(path)")
        case .finding: AIText.text("ai.cite.finding")
        case .briefing: AIText.text("ai.cite.briefing")
        case .other: AIText.text("ai.cite.other")
        }
    }

    private static func split(_ s: String, _ sep: Character) -> (String, String?) {
        guard let i = s.firstIndex(of: sep) else { return (s, nil) }
        return (String(s[..<i]), String(s[s.index(after: i)...]))
    }
}

/// What Why? shows: the model, the route, the instructions and the date, never hidden behind a code comment.
public struct AIWhy: Equatable, Sendable {
    public var provenance: String
    public var promptVersion: Int64?
    public var createdAt: Date?
    public var bytesSent: Int64
    public var removedNotes: [String]
    public var refreshing: Bool
}

public struct AIChangeLine: Equatable, Sendable, Identifiable {
    public var id: Int
    public var kindLabel: String
    public var concept: String
    public var before: String?
    public var after: String?
}

public struct AICitedLine: Equatable, Sendable, Identifiable {
    public var id: Int
    public var text: String
    /// One per `sources` entry, in order; a position the evidence list lacks is dropped.
    public var sources: [AIEvidenceRef]
}

/// A checked AI answer in the shape the surfaces draw.
public struct AIReadingContent: Equatable, Sendable {
    public var oneLiner: String?
    public var abstract: String?
    public var changes: [AIChangeLine]
    public var sentences: [AICitedLine]
    /// The model said there is too little to answer.
    public var insufficient: Bool
    public var why: AIWhy

    static func make(_ r: AISubjectResult) -> AIReadingContent? {
        guard r.status == nil || r.status == .ok, let out = r.output else { return nil }
        let why = AIWhy(
            provenance: r.provenance ?? r.modelGeneration ?? "",
            promptVersion: r.promptVersion, createdAt: r.createdAt ?? r.updatedAt,
            bytesSent: r.bytesSent, removedNotes: r.notes ?? [], refreshing: r.refreshing ?? false
        )
        let refs = r.evidence.map(AIEvidenceRef.init(raw:))
        return AIReadingContent(
            oneLiner: out.summary?.oneLiner, abstract: out.summary?.abstract,
            changes: (out.change?.changes ?? []).enumerated().map { i, c in
                AIChangeLine(id: i, kindLabel: changeLabel(c.kind), concept: c.concept, before: c.before, after: c.after)
            },
            sentences: (out.answer?.sentences ?? []).enumerated().map { i, s in
                AICitedLine(id: i, text: s.text, sources: s.sources.compactMap { refs.indices.contains(Int($0)) ? refs[Int($0)] : nil })
            },
            insufficient: out.answer?.insufficient ?? false, why: why
        )
    }

    static func changeLabel(_ kind: String) -> String {
        switch kind {
        case "added": AIText.text("ai.change.added")
        case "removed": AIText.text("ai.change.removed")
        case "changed_meaning": AIText.text("ai.change.changed_meaning")
        case "clarified": AIText.text("ai.change.clarified")
        case "reorganized": AIText.text("ai.change.reorganized")
        case "cosmetic": AIText.text("ai.change.cosmetic")
        default: AIText.text("ai.change.other")
        }
    }
}

/// Every state of an AI surface; each is said in a sentence (CLAUDE.md), none is an error toast.
public enum AIReadingState: Equatable, Sendable {
    /// Not asked yet.
    case idle
    /// Queued or being written on this Mac.
    case summarising
    case ready(AIReadingContent)
    /// AI is off or unavailable; the reason says why in plain words.
    case off(AIUnavailableReason?)
    /// Nothing readable to summarise.
    case nothing
    /// The model gave nothing Plumb could check.
    case failed

    public static func offText(_ reason: AIUnavailableReason?) -> String {
        switch reason {
        case .some(.disabled): AIText.text("ai.off.disabled")
        case .some(.unsupportedDevice): AIText.text("ai.off.unsupported_device")
        case .some(.modelNotReady): AIText.text("ai.off.model_not_ready")
        case .some(.onDeviceOnly): AIText.text("ai.off.on_device_only")
        default: AIText.text("ai.off.unknown")
        }
    }

    /// The state an `ai.results.get` answer means for one task.
    public static func from(_ result: AIResultsGetResult, task: AITask, audience: String?) -> AIReadingState? {
        guard result.ai.available else { return .off(result.ai.reason) }
        let mine = result.results.filter { $0.task == task && (audience == nil || $0.audience == audience) }
        guard let r = mine.first else { return nil }
        return from(r)
    }

    public static func from(_ r: AISubjectResult) -> AIReadingState {
        if let content = AIReadingContent.make(r) { return .ready(content) }
        if r.route == .queued { return .summarising }
        if r.status == .failed || r.status == .refused { return .failed }
        return .nothing
    }

    /// The state an `ai.request` answer means.
    public static func from(_ r: AIRequestResult) -> AIReadingState {
        if !r.ai.available { return .off(r.ai.reason) }
        if let res = r.result { return from(res) }
        switch r.route {
        case .queued: return .summarising
        default:
            return r.skipReason == "ai_off" ? .off(r.ai.reason) : (r.skipReason == "no_worker" ? .summarising : .nothing)
        }
    }
}
