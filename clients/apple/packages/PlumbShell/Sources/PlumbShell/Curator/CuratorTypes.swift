import Foundation
import PlumbClient

// The review screen's data (design/ideas.ai-curator.md section 2). The shapes mirror plumbd's curator suggestions
// (backend/internal/service/curator, ac-07) field for field, so the RPC that serves them decodes straight into these.

/// One thing Plumb names: a document, system, file, claim, finding or decision.
public struct CuratorRef: Codable, Hashable, Sendable {
    /// The thing's stable id in the index ("doc:<uid>", "system:weather", "file:src/a.go").
    public var id: String
    /// How a screen names it ("Weather", "README.md"); empty when only the id is known.
    public var name: String?

    public init(id: String, name: String? = nil) {
        self.id = id
        self.name = name
    }

    /// What the screen shows: the name, else the id without its "system:" or "file:" prefix.
    public var label: String {
        if let name, !name.trimmingCharacters(in: .whitespaces).isEmpty { return name }
        guard let colon = id.firstIndex(of: ":") else { return id }
        let rest = id[id.index(after: colon)...]
        return rest.isEmpty ? id : String(rest)
    }
}

/// One quoted piece of what a suggestion rests on.
public struct CuratorEvidence: Codable, Hashable, Sendable {
    /// Where it comes from ("doc:<uid>#S3", "file:src/a.go#L12").
    public var ref: String
    /// The exact words the AI relied on; plumbd keeps only quotes that are really there.
    public var quote: String?

    public init(ref: String, quote: String? = nil) {
        self.ref = ref
        self.quote = quote
    }
}

/// What the AI said about Plumb's guess.
public enum CuratorVerdict: String, Codable, Hashable, Sendable {
    /// A different answer is right (the suggestion's target), or nothing (no target).
    case change
    /// Plumb's guess is right.
    case confirm
    /// The AI looked and the evidence doesn't settle it: it stays "not sure".
    case notSure = "not_sure"

    public init(from decoder: any Decoder) throws {
        // A verdict this build doesn't know is treated as "not sure": never shown as a fix it can't explain.
        self = CuratorVerdict(rawValue: try decoder.singleValueContainer().decode(String.self)) ?? .notSure
    }
}

/// One AI suggestion for the review screen. Nothing is applied until the person accepts it.
public struct CuratorSuggestion: Codable, Identifiable, Hashable, Sendable {
    /// Stable per link (kind and subject).
    public var id: String
    /// What sort of link this is ("doc.system", "system.summary"...). Open: an unknown kind shows generically.
    public var kind: String
    /// The system the suggestion is grouped under.
    public var system: CuratorRef
    /// The thing the link is about.
    public var subject: CuratorRef
    /// What Plumb shows now, in plain words ("Not sure which document describes Weather.").
    public var shows: String
    /// Plumb's own guess, when it had one.
    public var guess: CuratorRef?
    public var verdict: CuratorVerdict
    /// The AI's answer; nil when it is not sure, and on a change to "nothing".
    public var target: CuratorRef?
    /// How sure the AI is, 0...1.
    public var confidence: Double
    public var evidence: [CuratorEvidence]
    /// The AI's reasoning, or why it is not sure.
    public var why: String?
    /// "removes": the suggestion clears a problem by taking something away, so a person must look.
    public var flags: [String]
    /// What a flag means for the person, in plain words.
    public var note: String?
    /// Where the answer came from.
    public var provider: String?
    public var model: String?
    public var onDevice: Bool
    public var createdAt: Date?

    public init(
        id: String, kind: String, system: CuratorRef, subject: CuratorRef, shows: String, guess: CuratorRef? = nil,
        verdict: CuratorVerdict, target: CuratorRef? = nil, confidence: Double, evidence: [CuratorEvidence] = [],
        why: String? = nil, flags: [String] = [], note: String? = nil, provider: String? = nil, model: String? = nil,
        onDevice: Bool = true, createdAt: Date? = nil
    ) {
        self.id = id
        self.kind = kind
        self.system = system
        self.subject = subject
        self.shows = shows
        self.guess = guess
        self.verdict = verdict
        self.target = target
        self.confidence = confidence
        self.evidence = evidence
        self.why = why
        self.flags = flags
        self.note = note
        self.provider = provider
        self.model = model
        self.onDevice = onDevice
        self.createdAt = createdAt
    }

    enum CodingKeys: String, CodingKey {
        case id, kind, system, subject, shows, guess, verdict, target, confidence, evidence, why, flags, note
        case provider, model
        case onDevice = "on_device"
        case createdAt = "created_at"
    }

    public init(from decoder: any Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        kind = try c.decode(String.self, forKey: .kind)
        system = try c.decode(CuratorRef.self, forKey: .system)
        subject = try c.decode(CuratorRef.self, forKey: .subject)
        shows = try c.decodeIfPresent(String.self, forKey: .shows) ?? ""
        guess = try c.decodeIfPresent(CuratorRef.self, forKey: .guess)
        verdict = try c.decode(CuratorVerdict.self, forKey: .verdict)
        target = try c.decodeIfPresent(CuratorRef.self, forKey: .target)
        confidence = try c.decodeIfPresent(Double.self, forKey: .confidence) ?? 0
        evidence = try c.decodeIfPresent([CuratorEvidence].self, forKey: .evidence) ?? []
        why = try c.decodeIfPresent(String.self, forKey: .why)
        flags = try c.decodeIfPresent([String].self, forKey: .flags) ?? []
        note = try c.decodeIfPresent(String.self, forKey: .note)
        provider = try c.decodeIfPresent(String.self, forKey: .provider)
        model = try c.decodeIfPresent(String.self, forKey: .model)
        onDevice = try c.decodeIfPresent(Bool.self, forKey: .onDevice) ?? false
        createdAt = try c.decodeIfPresent(Date.self, forKey: .createdAt)
    }

    /// The flag plumbd sets on a suggestion that clears a problem by taking something away.
    public static let removesFlag = "removes"

    /// The suggestion takes something away (a summary, a link): never accepted quietly or in bulk.
    public var removes: Bool { flags.contains(Self.removesFlag) }

    /// There is an answer to accept: the AI changed or confirmed the guess, with quoted evidence. A "not sure"
    /// stays "not sure" until a person gives the answer with Edit.
    public var hasAnswer: Bool { verdict != .notSure && !evidence.isEmpty }

    /// Accept All may take it: it has an answer and takes nothing away.
    public var acceptableInBulk: Bool { hasAnswer && !removes }
}

/// What a person decided about one suggestion.
public enum CuratorAction: String, Codable, Hashable, Sendable {
    /// Use the AI's answer (or the person's edited one): plumbd writes a correction to `.plumb/curation.json`.
    case accept
    /// The AI is wrong: Plumb keeps its own answer and the suggestion is put away.
    case notThis = "not_this"
}

/// One decision sent to plumbd.
public struct CuratorDecision: Codable, Hashable, Sendable {
    public var suggestionID: String
    public var action: CuratorAction
    /// The person's own answer from Edit; nil uses the AI's. `CuratorDecision.none` means "nothing belongs here".
    public var answer: String?

    /// The answer that means "nothing belongs here" (curation's "none").
    public static let none = "none"

    public init(suggestionID: String, action: CuratorAction, answer: String? = nil) {
        self.suggestionID = suggestionID
        self.action = action
        self.answer = answer
    }

    enum CodingKeys: String, CodingKey {
        case suggestionID = "suggestion_id"
        case action, answer
    }
}

public struct CuratorSuggestionsParams: Codable, Hashable, Sendable {
    public var repoID: String
    public init(repoID: String) { self.repoID = repoID }
    enum CodingKeys: String, CodingKey { case repoID = "repo_id" }
}

public struct CuratorSuggestionsResult: Codable, Hashable, Sendable {
    /// The suggestions nobody has decided yet.
    public var suggestions: [CuratorSuggestion]
    /// Guesses the AI is still looking at; the screen never says "nothing to check" while this is above zero.
    public var waiting: Int

    public init(suggestions: [CuratorSuggestion], waiting: Int = 0) {
        self.suggestions = suggestions
        self.waiting = waiting
    }
}

public struct CuratorDecideParams: Codable, Hashable, Sendable {
    public var repoID: String
    public var decisions: [CuratorDecision]
    /// True for Accept All: the entries are recorded as one bulk accept.
    public var bulk: Bool
    public var meta: WriteMeta

    public init(repoID: String, decisions: [CuratorDecision], bulk: Bool, meta: WriteMeta) {
        self.repoID = repoID
        self.decisions = decisions
        self.bulk = bulk
        self.meta = meta
    }

    enum CodingKeys: String, CodingKey {
        case repoID = "repo_id"
        case decisions, bulk
        case meta = "_meta"
    }
}

public struct CuratorDecideResult: Codable, Hashable, Sendable {
    /// Names this one step, so Undo can reverse exactly it.
    public var receipt: String
    public init(receipt: String) { self.receipt = receipt }
}

public struct CuratorUndoParams: Codable, Hashable, Sendable {
    public var repoID: String
    public var receipt: String
    public var meta: WriteMeta

    public init(repoID: String, receipt: String, meta: WriteMeta) {
        self.repoID = repoID
        self.receipt = receipt
        self.meta = meta
    }

    enum CodingKeys: String, CodingKey {
        case repoID = "repo_id"
        case receipt
        case meta = "_meta"
    }
}

/// What "Check Plumb's Guesses" needs from plumbd: the stored AI suggestions (ac-07), one call that records
/// decisions (an Accept writes `.plumb/curation.json` through ac-05, so the next index run gives the corrected
/// answer), and one that reverses a step. A protocol of its own, like `SessionReviewBackend`: a backend without it
/// still compiles, and the screen says the feature isn't in the running Plumb service.
public protocol CuratorBackend: Sendable {
    func curatorSuggestions(_ params: CuratorSuggestionsParams) async throws -> CuratorSuggestionsResult
    func curatorDecide(_ params: CuratorDecideParams) async throws -> CuratorDecideResult
    func curatorUndo(_ params: CuratorUndoParams) async throws
}
