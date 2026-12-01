import Foundation
import SwiftUI

/// How the reader words and shows where a document lives (pp-07, design/ideas.user-profiles.md): the two registers of
/// the one catalogue. `plain` (the "I'm not technical" profile) shows the folder in words and keeps the raw path,
/// the branch and commit ids in tooltips, the inspector and the copy actions; `technical` (the developer profile)
/// keeps them on the page. A profile only sets the default: the same facts are one hover or one inspector away for
/// everyone.
///
/// PlumbRender cannot import PlumbShell (where `UserProfile` lives), so the reader reads the chosen profile through
/// the same UserDefaults key (`profileKey`), which PlumbShell's `ProfileDefaults.key` is defined from: one key, one
/// place. A host (a test, a preview) can override it with `.environment(\.readerWording, ...)`.
public enum ReaderWording: String, Sendable, Equatable, CaseIterable {
    case technical, plain

    /// The UserDefaults key of the chosen profile; `ProfileDefaults.key` is this value.
    public static let profileKey = "profile.current"

    /// The raw profile value that means the developer profile.
    static let developerProfile = "developer"

    /// The wording for a stored profile value: only "developer" is technical; a missing or unknown value is the
    /// reader profile, the app's fallback.
    public init(profileRawValue: String?) {
        self = profileRawValue == Self.developerProfile ? .technical : .plain
    }

    public static func current(in defaults: UserDefaults = .standard) -> ReaderWording {
        ReaderWording(profileRawValue: defaults.string(forKey: profileKey))
    }
}

private struct ReaderWordingKey: EnvironmentKey {
    static let defaultValue: ReaderWording? = nil
}

extension EnvironmentValues {
    /// Overrides the wording the profile chooses (tests, previews); nil follows the profile.
    public var readerWording: ReaderWording? {
        get { self[ReaderWordingKey.self] }
        set { self[ReaderWordingKey.self] = newValue }
    }
}

/// Reads the profile's wording inside a view and redraws it the moment the profile changes: declare
/// `private let reading = ReaderWordingReading()` and use `reading.wording`. A test or preview overrides it with
/// `.environment(\.readerWording, ...)`.
struct ReaderWordingReading: DynamicProperty {
    @AppStorage(ReaderWording.profileKey) private var profileRawValue: String = ""
    @Environment(\.readerWording) private var override

    var wording: ReaderWording { override ?? ReaderWording(profileRawValue: profileRawValue) }
}

extension ReaderWording {
    /// What the inspector's findings tab, and every sentence that names it, calls the Findings page: the same name the
    /// sidebar gives it in this wording ("Things to check" for a reader, "Findings" for a developer). PlumbRender cannot
    /// import PlumbShell's table (`SidebarDestination.title(register:)`), so the two plain strings are kept equal by a
    /// test (`ReaderWordingMatchesShellTests`).
    public var findingsName: String {
        switch self {
        case .technical: InspectorText.string("tab.findings", "Findings")
        case .plain: InspectorText.string("tab.findings.plain", "Things to check")
        }
    }

    /// The tooltip of the findings tab.
    var findingsTabHelp: String {
        switch self {
        case .technical: InspectorText.string("tab.findings.help", "Findings: problems Plumb found in this document, and what to do about them.")
        case .plain: InspectorText.string("tab.findings.help.plain", "Things to check: problems Plumb found in this document, and what to do about them.")
        }
    }

    /// "Show findings" under the About tab's count.
    var showFindingsButton: String {
        switch self {
        case .technical: InspectorText.string("about.showFindings", "Show findings")
        case .plain: InspectorText.string("about.showFindings.plain", "Show things to check")
        }
    }

    /// What the findings tab says while Plumb is still reading.
    var findingsAppearWhenDone: String {
        switch self {
        case .technical: ReaderIndexingText.findings
        case .plain: ReaderIndexingText.findingsPlain
        }
    }

    /// The hint of the header seal that opens the findings tab.
    var sealOpensHint: String {
        switch self {
        case .technical: ReaderScreenText.sealOpensHint
        case .plain: String(localized: "reader.seal.opensFindings.plain", defaultValue: "Opens the Things to check tab in the inspector.", table: "ReaderScreen", bundle: .module)
        }
    }
}

/// Reader sentences that name an AI tool or a finding, in both wordings (pp-19): the reader profile says "AI assistant"
/// and "thing to check", the developer profile "AI agent" and "finding". One pair of keys per phrase in
/// `ReaderInspector.xcstrings` (`wording.<name>` and `wording.<name>.plain`); the Mac app's menu and every other screen use the
/// same two names for the copy command (`CommandText.copyForAI`), kept equal by a test (`ReaderWordingMatchesShellTests`).
extension ReaderWording {
    private func pick(_ name: String, _ technical: String, _ plain: String) -> String {
        switch self {
        case .technical: InspectorText.string("wording.\(name)", technical)
        case .plain: InspectorText.string("wording.\(name).plain", plain)
        }
    }

    /// The one copy command's name: "Copy for an AI Agent" or "Copy for an AI Assistant".
    public var copyForAI: String { pick("copyForAI", "Copy for an AI Agent", "Copy for an AI Assistant") }
    var copyForAIHelp: String {
        pick(
            "copyForAI.help", "Copies what an AI agent needs to fix this statement: the statement, what changed and what to do.",
            "Copies what an AI assistant needs to fix this statement: the statement, what changed and what to do."
        )
    }

    var fixCopiedNotice: String {
        pick("fixCopied", "Fix copied. Paste it into your AI agent.", "Fix copied. Paste it into your AI assistant.")
    }

    var recordRefutedNote: String {
        pick(
            "recordRefuted.note", "Marks this claim as wrong. AI agents are told not to repeat it.",
            "Marks this claim as wrong. AI assistants are told not to repeat it."
        )
    }

    /// The hint over a claim whose text changed since it was checked (the Mac reader window shows it).
    public var evidenceChanged: String {
        pick("evidenceChanged", "The text this finding points to has changed.", "The text this refers to has changed.")
    }

    var openFinding: String { pick("openFinding", "Open Finding", "Open Thing to Check") }
    var openFindingHelp: String {
        pick("openFinding.help", "Opens the finding Plumb recorded for this statement.", "Opens the thing to check that Plumb recorded for this statement.")
    }

    var findingsLoading: String { pick("findings.loading", "Reading findings\u{2026}", "Reading things to check\u{2026}") }
    var findingsEmptyTitle: String { pick("findings.empty.title", "No findings", "Nothing to check") }

    /// "Agent says" beside a claim an AI tool asserted.
    var basisAttested: String { pick("basis.attested", "Agent says", "AI assistant says") }

    /// The name of an AI tool as an actor in the history.
    var actorAgent: String { pick("actor.agent", "Agent", "AI assistant") }
    var intentAgentInstructions: String { pick("intent.agentInstructions", "Agent instructions", "AI assistant instructions") }
    var overlayFinding: String { pick("overlay.finding", "Finding", "Thing to check") }

    /// The sentence over the refute sheet's fields.
    var refuteExplain: String {
        pick(
            "refute.explain",
            "AI agents are told this claim is wrong, so they stop repeating it. Plumb remembers your decision, and every claim that says the same thing shows as refuted.",
            "AI assistants are told this claim is wrong, so they stop repeating it. Plumb remembers your decision, and every claim that says the same thing shows as refuted."
        )
    }

    /// "1 finding" / "3 findings" on a document's hover peek.
    func findingsCount(_ count: Int) -> String {
        if count == 1 { return pick("peek.finding.one", "1 finding", "1 thing to check") }
        return String(format: pick("peek.finding.other", "%d findings", "%d things to check"), count)
    }
}
