import Foundation
import SwiftUI

/// Words of the Change Report (`Resources/ChangeReport.xcstrings`).
enum ChangeReportText {
    static let table = "ChangeReport"

    static func resource(_ key: String) -> LocalizedStringResource {
        ShellText.resource(String.LocalizationValue(key), table: table)
    }

    static func plain(_ key: String) -> String {
        String(localized: resource(key))
    }

    /// A sentence with `%@` / `%lld` places, filled in.
    static func format(_ key: String, _ args: any CVarArg...) -> String {
        String(format: plain(key), arguments: args)
    }

    static func short(_ commit: String?) -> String {
        guard let commit else { return plain("cr.version.working") }
        return String(commit.prefix(7))
    }

    static func percent(_ ratio: Double) -> String {
        ratio.formatted(.percent.precision(.fractionLength(0)))
    }
}
