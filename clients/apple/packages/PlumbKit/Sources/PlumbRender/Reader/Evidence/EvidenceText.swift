import Foundation

/// The words of the evidence card and the claim popover (table `ReaderEvidence`). Keys and English text are kept in
/// step with `Resources/ReaderEvidence.xcstrings`; the English default also applies if the table cannot be loaded.
enum EvidenceText {
    static func t(_ key: StaticString, _ english: String.LocalizationValue) -> String {
        String(localized: key, defaultValue: english, table: "ReaderEvidence", bundle: .module)
    }

    static var supportedBy: String { t("evidence.supportedBy", "Supported by") }
    static var whatChanged: String { t("evidence.whatChanged", "What changed") }
    static var aiRead: String { t("evidence.aiRead", "AI read") }
    static var noEvidence: String { t("evidence.none", "No supporting evidence found") }
    static var notChecked: String { t("evidence.notChecked", "Not checked yet. Plumb has not looked for evidence for this claim.") }
    static var openCode: String { t("evidence.openCode", "Open code") }
    static var recordRefuted: String { t("evidence.recordRefuted", "Record as refuted…") }
    static var moreActions: String { t("evidence.moreActions", "More actions") }
    static var loading: String { t("evidence.loading", "Loading the claim…") }
    static var removed: String { t("evidence.removed", "Removed") }
    static var added: String { t("evidence.added", "Added") }
    static var claim: String { t("evidence.claim", "Claim") }
    static var asserted: String { t("claim.strength.asserted", "Asserted") }
    static var hedged: String { t("claim.strength.hedged", "Hedged") }
    static var neverVerified: String { t("claim.neverVerified", "Never verified") }
    static var refutedHeading: String { t("claim.refuted", "Recorded as refuted") }

    static func hedged(cue: String) -> String {
        String(format: t("claim.strength.hedged.cue", "Hedged: ‘%@’"), cue)
    }

    static func repoLabel(_ label: String, mapsTo strength: String) -> String {
        String(format: t("claim.repoLabel", "Repo label: %@ → %@"), label, strength)
    }

    static func verifiedSeal(commit: String) -> String {
        String(format: t("evidence.verifiedSeal", "verified %@"), commit)
    }

    static func lastVerified(date: String, commit: String, actor: String) -> String {
        String(format: t("claim.lastVerified", "Last verified %@ · %@ · by %@"), date, commit, actor)
    }

    static func refutedBy(actor: String, date: String) -> String {
        String(format: t("claim.refuted.by", "%@ · %@"), actor, date)
    }

    static func correctStatement(_ text: String) -> String {
        String(format: t("claim.refuted.correct", "Correct statement: %@"), text)
    }

    static func actionKey(_ key: String, title: String) -> String {
        String(format: t("evidence.actionKey", "%@, key %@"), title, key)
    }

    static func summary(claim: String, state: String, strength: String, evidence: Int, hasAIRead: Bool) -> String {
        var parts = [t("evidence.claim", "Claim") + ": " + claim, state, strength]
        parts.append(evidence == 1 ? t("evidence.summary.count.one", "1 evidence item") : String(format: t("evidence.summary.count", "%lld evidence items"), evidence))
        if hasAIRead { parts.append(t("evidence.summary.aiRead", "Includes an AI read, a hypothesis")) }
        return parts.joined(separator: ". ")
    }
}
