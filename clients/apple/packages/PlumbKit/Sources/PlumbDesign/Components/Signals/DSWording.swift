import SwiftUI

/// The word register the design system's own strings follow: the developer's names or the reader's (pp-19). PlumbDesign
/// cannot import PlumbShell's profile, so it reads the stored profile key itself (the same key `ReaderWording` and
/// `ProfileDefaults` use). It carries no page names: those come from the caller (`InspectorSectionKind.title(findingsPageName:)`).
/// It only chooses between two catalog strings, the developer's and the reader's ("AI agent" or "AI assistant", "finding" or
/// "thing to check").
public enum DSWording: Sendable {
    case technical, plain

    /// The UserDefaults key of the chosen profile (`ProfileDefaults.key`).
    public static let profileKey = "profile.current"

    /// Only "developer" is technical; a missing or unknown value is the reader profile, the app's fallback.
    public init(profileRawValue: String?) {
        self = profileRawValue == "developer" ? .technical : .plain
    }

    /// The wording of the profile stored now, for strings built when asked.
    public static func current(in defaults: UserDefaults = .standard) -> DSWording {
        DSWording(profileRawValue: defaults.string(forKey: profileKey))
    }
}

/// Reads the wording inside a view and redraws it the moment the profile changes: declare
/// `private let reading = DSWordingReading()` and use `reading.wording`.
struct DSWordingReading: DynamicProperty {
    @AppStorage(DSWording.profileKey) private var profileRawValue: String = ""

    var wording: DSWording { DSWording(profileRawValue: profileRawValue) }
}
