import Foundation

/// Plain words of the way into Session review. Every string lives in `SessionReviewEntry.xcstrings`.
enum SessionReviewEntryText {
    static let table = "SessionReviewEntry"

    static func resource(_ key: String.LocalizationValue) -> LocalizedStringResource {
        ShellText.resource(key, table: table)
    }

    static func string(_ key: String.LocalizationValue) -> String {
        String(localized: resource(key))
    }

    static var title: String { string("sre.title") }
    static var close: String { string("sre.close") }
    static var closeHelp: String { string("sre.close.help") }
    static var choose: String { string("sre.choose") }
    static var chooseHelp: String { string("sre.choose.help") }
    static var cancel: String { string("sre.cancel") }
    static var panelMessage: String { string("sre.panel.message") }
    static var panelPrompt: String { string("sre.panel.prompt") }
    static var reviewed: String { string("sre.row.reviewed") }
    static var reviewedHelp: String { string("sre.row.reviewed.help") }
    static func rowHelp(path: String) -> String { string("sre.row.help \(path)") }
    static var dropNeedsRepo: String { string("sre.drop.needsRepo") }
    static var dropHint: LocalizedStringResource { resource("sre.drop.hint") }

    static func intro(listing: Bool) -> String { string(listing ? "sre.intro.list" : "sre.intro.choose") }

    static func note(_ note: SessionReviewEntryModel.Note) -> String {
        switch note {
        case .sessionFileNotFound: string("sre.notFound")
        }
    }
}
