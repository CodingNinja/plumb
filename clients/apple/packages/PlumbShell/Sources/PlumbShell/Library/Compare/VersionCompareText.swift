import Foundation
import SwiftUI

/// Words of Compare Versions (`Resources/VersionCompare.xcstrings`).
enum VersionCompareText {
    static let table = "VersionCompare"

    static func resource(_ key: String) -> LocalizedStringResource {
        ShellText.resource(String.LocalizationValue(key), table: table)
    }

    static func plain(_ key: String) -> String {
        String(localized: resource(key))
    }

    static func format(_ key: String, _ args: any CVarArg...) -> String {
        String(format: plain(key), arguments: args)
    }
}
