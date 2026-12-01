import Foundation
import PlumbClient

extension ShellText {
    /// The table of `Resources/AnnotationsSettings.xcstrings` (Settings › Annotations, an-07).
    static let annotationsTable = "AnnotationsSettings"

    static func annotations(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: annotationsTable)
    }

    /// A string with a reader wording (`ann.plain.*`), chosen by the profile stored now (built when asked).
    static func annotations(_ key: String.LocalizationValue, plain: String.LocalizationValue) -> LocalizedStringResource {
        resource(PageNames.currentRegister == .plain ? plain : key, table: annotationsTable)
    }
}

/// The pane's words as strings, where a row, its tooltip and its VoiceOver label must say the same thing.
enum AnnotationsWords {
    static func string(_ key: String.LocalizationValue) -> String {
        String(localized: ShellText.annotations(key))
    }

    /// What the ledger holds, in plain words, leaving out what is zero ("3 rules you set, 1 statement you corrected").
    static func counts(_ c: AnnotationCounts) -> String {
        var parts: [String] = []
        let n = { (value: Int64) in Int(value) }
        if c.findingStates > 0 { parts.append(String(localized: ShellText.annotations("ann.count.findingStates \(n(c.findingStates))"))) }
        if c.suppressions > 0 { parts.append(String(localized: ShellText.annotations("ann.count.suppressions \(n(c.suppressions))"))) }
        if c.docOverrides > 0 { parts.append(String(localized: ShellText.annotations("ann.count.docOverrides \(n(c.docOverrides))"))) }
        if c.verifications > 0 { parts.append(String(localized: ShellText.annotations("ann.count.verifications \(n(c.verifications))"))) }
        if c.tripwires > 0 { parts.append(String(localized: ShellText.annotations("ann.count.tripwires \(n(c.tripwires))"))) }
        if c.refutations > 0 { parts.append(String(localized: ShellText.annotations("ann.count.refutations \(n(c.refutations))"))) }
        return parts.formatted(.list(type: .and, width: .standard))
    }

    /// What kinds of judgments a document's waiting judgments are, in plain words; an unknown kind from a newer
    /// service reads as "other judgments".
    static func kinds(_ kinds: [String]) -> String {
        let words = kinds.map { kind -> String in
            switch kind {
            case "finding_states": string("ann.kind.findingStates")
            case "suppressions": string("ann.kind.suppressions")
            case "doc_overrides": string("ann.kind.docOverrides")
            case "verifications": string("ann.kind.verifications")
            case "tripwires": string("ann.kind.tripwires")
            case "refutations": string("ann.kind.refutations")
            default: string("ann.kind.other")
            }
        }
        return Array(NSOrderedSet(array: words)).compactMap { $0 as? String }.formatted(.list(type: .and, width: .standard))
    }

    /// "orphan.no_inbound@1" is the check's name for the service; the pane shows it without the version.
    static func checkName(_ rule: String) -> String {
        String(rule.split(separator: "@").first ?? Substring(rule))
    }

    static func size(_ bytes: Int64) -> String {
        ByteCountFormatter.string(fromByteCount: bytes, countStyle: .file)
    }
}
