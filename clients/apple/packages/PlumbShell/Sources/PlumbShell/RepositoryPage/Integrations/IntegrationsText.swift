import Foundation

/// The Integrations tab's strings: `Resources/RepositoryIntegrations.xcstrings`.
enum IntegrationsText {
    static let table = "RepositoryIntegrations"

    static func string(_ key: String.LocalizationValue) -> LocalizedStringResource {
        ShellText.resource(key, table: table)
    }
}
