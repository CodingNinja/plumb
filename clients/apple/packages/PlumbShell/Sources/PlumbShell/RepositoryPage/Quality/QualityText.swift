import Foundation

/// The Quality tab's strings: `Resources/RepositoryQuality.xcstrings`.
enum QualityText {
    static let table = "RepositoryQuality"

    static func string(_ key: String.LocalizationValue) -> LocalizedStringResource {
        ShellText.resource(key, table: table)
    }

    static func title(_ id: QualityMeasureID) -> LocalizedStringResource { string(String.LocalizationValue(stringLiteral: "quality.\(id.rawValue).title")) }
    static func help(_ id: QualityMeasureID) -> LocalizedStringResource { string(String.LocalizationValue(stringLiteral: "quality.\(id.rawValue).help")) }
    static func action(_ id: QualityMeasureID) -> LocalizedStringResource { string(String.LocalizationValue(stringLiteral: "quality.\(id.rawValue).action")) }

    static func value(_ v: QualityValue) -> LocalizedStringResource {
        if let total = v.total { return string("quality.value.of \(v.count) \(total)") }
        return string("quality.value.count \(v.count)")
    }
}
