import Foundation
import SwiftUI

/// Copy of the Add Repository flow (`Resources/AddRepository.xcstrings`).
enum AddRepositoryText {
    static let table = "AddRepository"

    static func resource(_ key: String.LocalizationValue) -> LocalizedStringResource {
        ShellText.resource(key, table: table)
    }

    static func string(_ key: String.LocalizationValue) -> String {
        String(localized: resource(key))
    }

    static func adding(_ name: String) -> LocalizedStringResource { resource("addrepo.adding \(name)") }
    static func addingDetail() -> LocalizedStringResource { resource("addrepo.adding.detail") }
    static func addingAccessibility(_ name: String) -> LocalizedStringResource { resource("addrepo.adding.a11y \(name)") }
    static func failedTitle(_ name: String) -> LocalizedStringResource { resource("addrepo.failed.title \(name)") }

    /// The one sentence for why it failed and what to do.
    static func failedMessage(_ failure: AddRepositoryFailure) -> LocalizedStringResource {
        let name = failure.folderName
        switch failure.kind {
        case .notARepository: return resource("addrepo.failed.not_a_repository \(name)")
        case .notAFolder: return resource("addrepo.failed.not_a_folder \(name)")
        case .noAccess: return resource("addrepo.failed.no_access \(name)")
        case .notRunning: return resource("addrepo.failed.not_running")
        case .cannotAdd: return resource("addrepo.failed.cannot_add")
        case .other: return resource("addrepo.failed.other \(name)")
        }
    }
}
