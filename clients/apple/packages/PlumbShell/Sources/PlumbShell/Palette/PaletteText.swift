import Foundation

extension ShellText {
    /// The table of `Resources/Palette.xcstrings`.
    static func palette(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: "Palette")
    }
}

extension PaletteKind {
    /// The section heading: the page's name in the profile's wording (`PageNames`), as the sidebar says it.
    var sectionTitle: LocalizedStringResource {
        switch self {
        case .system: PageNames.title(of: .systems, register: PageNames.currentRegister)
        case .document: PageNames.title(of: .documents, register: PageNames.currentRegister)
        case .decision: PageNames.title(of: .decisions, register: PageNames.currentRegister)
        case .idea: PageNames.title(of: .ideas, register: PageNames.currentRegister)
        case .command: ShellText.palette("palette.section.commands")
        }
    }

    /// What VoiceOver calls one row of this kind: "Project area" in the reader wording, "System" in the developer wording
    /// (the same choice as the section heading above; the other kinds are one word in both).
    var singularTitle: LocalizedStringResource {
        switch self {
        case .system: ShellText.palette(PageNames.currentRegister == .plain ? "palette.plain.kind.system" : "palette.kind.system")
        case .document: ShellText.palette("palette.kind.document")
        case .decision: ShellText.palette("palette.kind.decision")
        case .idea: ShellText.palette("palette.kind.idea")
        case .command: ShellText.palette("palette.kind.command")
        }
    }
}
