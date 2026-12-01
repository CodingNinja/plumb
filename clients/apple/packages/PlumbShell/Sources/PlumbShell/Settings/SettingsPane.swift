import Foundation
import SwiftUI

/// The Settings window's panes, in the order APP_DESIGN §4.5.21 lists them (Companion is deferred past v1.0, so it
/// has no pane). General is built where the app has something to set; every other pane shows what it will hold as
/// plain text and says which task builds it (no fake controls).
public enum SettingsPane: String, CaseIterable, Identifiable, Sendable {
    case general
    case repositories
    case intelligence
    case notifications
    case agentsAPI
    case annotations
    case checks
    case privacy
    case advanced

    public var id: String { rawValue }

    /// Where the window remembers the pane the user left it on (`@AppStorage`), and where code that wants a pane
    /// shown sets it before `openSettings()`: `SettingsPane.advanced.show(opening: openSettings)`.
    public static let storageKey = "settings.lastPane"

    @MainActor
    public func show(opening openSettings: OpenSettingsAction, defaults: UserDefaults = .standard) {
        defaults.set(rawValue, forKey: Self.storageKey)
        openSettings()
    }

    public var symbolName: String {
        switch self {
        case .general: "gearshape"
        case .repositories: "externaldrive"
        case .intelligence: "sparkles"
        case .notifications: "bell"
        case .agentsAPI: "terminal"
        case .annotations: "highlighter"
        case .checks: "checklist"
        case .privacy: "hand.raised"
        case .advanced: "slider.horizontal.3"
        }
    }

    var title: LocalizedStringResource {
        switch self {
        case .general: ShellText.settings("settings.pane.general")
        case .repositories: ShellText.settings("settings.pane.repositories")
        case .intelligence: ShellText.settings("settings.pane.intelligence")
        case .notifications: ShellText.settings("settings.pane.notifications")
        case .agentsAPI:
            // The reader's name for the Agents page ("AI assistants", from `PageNames`) plus "& API".
            ShellText.settings("settings.pane.agentsAPI", plain: "settings.plain.pane.agentsAPI \(PageNames.string(of: .agents, register: .plain))")
        case .annotations: ShellText.settings("settings.pane.annotations")
        case .checks: ShellText.settings("settings.pane.checks")
        case .privacy: ShellText.settings("settings.pane.privacy")
        case .advanced: ShellText.settings("settings.pane.advanced")
        }
    }

    /// What the pane will hold (section name and what is in it), shown as plain text because no control exists yet.
    /// General has none: every one of its options is a real control.
    var plannedSections: [SettingsPlannedSection] {
        switch self {
        case .general, .checks, .agentsAPI, .intelligence, .repositories, .privacy, .advanced:
            []
        case .notifications:
            [
                .init(ShellText.settings("settings.notifications.master"), ShellText.settings("settings.notifications.master.about")),
                .init(ShellText.settings("settings.notifications.summary"), ShellText.settings("settings.notifications.summary.about")),
                .init(ShellText.settings("settings.notifications.alerts"), ShellText.settings("settings.notifications.alerts.about", plain: "settings.plain.notifications.alerts.about")),
                .init(ShellText.settings("settings.notifications.caps"), ShellText.settings("settings.notifications.caps.about")),
            ]
        case .annotations:
            [
                .init(ShellText.settings("settings.annotations.ledger"), ShellText.settings("settings.annotations.ledger.about")),
                .init(ShellText.settings("settings.annotations.share"), ShellText.settings("settings.annotations.share.about")),
                .init(ShellText.settings("settings.annotations.rules"), ShellText.settings("settings.annotations.rules.about")),
                .init(ShellText.settings("settings.annotations.export"), ShellText.settings("settings.annotations.export.about")),
            ]
        }
    }

    /// The options of the pane that are real controls today.
    public var hasControls: Bool {
        self == .general || self == .checks || self == .agentsAPI || self == .intelligence || self == .repositories
            || self == .annotations || self == .notifications || self == .privacy || self == .advanced
    }
}

/// One group of options a pane will hold, shown as text until the pane is built.
struct SettingsPlannedSection: Identifiable {
    let title: LocalizedStringResource
    let about: LocalizedStringResource
    var id: String { String(localized: title) }

    init(_ title: LocalizedStringResource, _ about: LocalizedStringResource) {
        self.title = title
        self.about = about
    }
}

extension LinkOpenPreference {
    var title: LocalizedStringResource {
        switch self {
        case .sameTab: ShellText.settings("settings.openLinksIn.sameTab")
        case .newTab: ShellText.settings("settings.openLinksIn.newTab")
        case .newWindow: ShellText.settings("settings.openLinksIn.newWindow")
        }
    }
}
