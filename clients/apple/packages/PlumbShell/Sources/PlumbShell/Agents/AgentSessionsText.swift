import Foundation
import PlumbClient
import SwiftUI

/// Plain words of the Sessions lens and of a session's receipt. Every string lives in `AgentSessions.xcstrings`.
enum AgentSessionsText {
    static let table = "AgentSessions"

    static func string(_ key: String.LocalizationValue) -> String {
        String(localized: ShellText.resource(key, table: table))
    }

    static var emptyTitle: String { string("agents.sessions.empty.title") }
    static var emptyBody: String { string("agents.sessions.empty.body") }
    static var unavailableTitle: String { string("agents.sessions.unavailable.title") }
    static var unavailableBody: String { string("agents.sessions.unavailable.body") }
    static var liveLabel: String { string("agents.sessions.live") }
    static var liveHelp: String { string("agents.sessions.live.help") }
    static func onBranch(_ branch: String) -> String { string("agents.sessions.branch \(branch)") }

    // MARK: How the session was detected

    /// The badge text: how Plumb knows this session happened. An unknown kind is shown as sent.
    static func detectionLabel(_ d: AgentDetection) -> String {
        switch d {
        case .hooked: string("agents.sessions.detection.hooked")
        case .mcp: string("agents.sessions.detection.mcp")
        case .inferred: string("agents.sessions.detection.inferred")
        default: d.rawValue
        }
    }

    /// What the badge means and what to do about it; an inferred session says why Plumb thinks an agent did it.
    static func detectionHelp(_ r: AgentSessionReceipt) -> String? {
        guard let d = r.detection else { return nil }
        let reason = r.detectionReason?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        switch d {
        case .hooked:
            return string("agents.sessions.detection.hooked.help")
        case .mcp:
            return string("agents.sessions.detection.mcp.help")
        case .inferred:
            return reason.isEmpty
                ? string("agents.sessions.detection.inferred.help")
                : string("agents.sessions.detection.inferred.reason.help \(reason)")
        default:
            return reason.isEmpty ? string("agents.sessions.detection.other.help") : reason
        }
    }

    /// "80% sure"; nil when Plumb is certain or does not say.
    static func confidence(_ r: AgentSessionReceipt) -> String? {
        guard let c = r.confidence, c < 1 else { return nil }
        let percent = Int((max(0, c) * 100).rounded())
        return string("agents.sessions.confidence \(percent)")
    }

    static var confidenceHelp: String { string("agents.sessions.confidence.help") }

    // MARK: Documents

    static func created(_ n: Int) -> String { string("agents.sessions.docs.created \(n)") }
    static func updated(_ n: Int) -> String { string("agents.sessions.docs.updated \(n)") }
    static func deleted(_ n: Int) -> String { string("agents.sessions.docs.deleted \(n)") }
    static var noDocChanges: String { string("agents.sessions.docs.none") }

    static func artifacts(_ n: Int) -> String { string("agents.sessions.artifacts \(n)") }
    static var artifactsHelp: String { string("agents.sessions.artifacts.help") }

    static func readWithFindings(_ n: Int) -> String { string("agents.sessions.readFindings \(n)") }
    static func findingsOn(_ path: String, _ open: Int) -> String { string("agents.sessions.readFindings.row \(path) \(open)") }

    static func moreItems(_ n: Int) -> String { string("agents.sessions.more \(n)") }

    static func consulted(_ yes: Bool) -> String {
        yes ? string("agents.sessions.consulted.yes") : string("agents.sessions.consulted.no")
    }

    static func consultedHelp(_ yes: Bool) -> String {
        yes ? string("agents.sessions.consulted.yes.help") : string("agents.sessions.consulted.no.help")
    }

    static func submissions(_ n: Int) -> String { string("agents.sessions.submissions \(n)") }

    // MARK: What it could not verify

    static var couldNotVerifyHeader: String { string("agents.sessions.couldNotVerify.header") }
    static var couldNotVerifyHelp: String { string("agents.sessions.couldNotVerify.help") }

    // MARK: The documentation gate

    static var gateHeader: String { string("agents.sessions.gate.header") }

    static func gateTitle(_ g: DocGate) -> String {
        switch g.status {
        case .pass: string("agents.sessions.gate.pass")
        case .warn: string("agents.sessions.gate.warn")
        default: string("agents.sessions.gate.notChecked")
        }
    }

    static func gateHelp(_ g: DocGate) -> String {
        switch g.status {
        case .pass: string("agents.sessions.gate.pass.help")
        case .warn: string("agents.sessions.gate.warn.help")
        default: string("agents.sessions.gate.notChecked.help")
        }
    }

    static func gateSymbol(_ g: DocGate) -> String {
        switch g.status {
        case .pass: "checkmark.circle"
        case .warn: "exclamationmark.triangle"
        default: "questionmark.circle"
        }
    }

    // MARK: Review

    static var reviewTitle: String { string("agents.sessions.review.title") }
    static var reviewHelp: String { string("agents.sessions.review.help") }
    static var reviewUnavailableHelp: String { string("agents.sessions.review.unavailable.help") }
}

/// What the Review Session… button does. The window that shows a session's transcript sets this once it exists
/// (sr-05); until then the button is disabled and its tooltip says what it will do.
public struct ReviewAgentSessionKey: EnvironmentKey {
    public static let defaultValue: (@MainActor (AgentSessionReceipt) -> Void)? = nil
}

public extension EnvironmentValues {
    /// Opens Session review for a session (the command `repository.reviewAgentSession`); nil when it is not available.
    var reviewAgentSession: (@MainActor (AgentSessionReceipt) -> Void)? {
        get { self[ReviewAgentSessionKey.self] }
        set { self[ReviewAgentSessionKey.self] = newValue }
    }
}

extension AgentSessionsText {
    static var lensHelp: String { string("agents.sessions.lens.help") }
    static var lensIntro: LocalizedStringResource { ShellText.resource("agents.sessions.lens.intro", table: table) }
}
