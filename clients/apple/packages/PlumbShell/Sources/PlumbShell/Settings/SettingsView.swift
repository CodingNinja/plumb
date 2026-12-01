import AppKit
import PlumbDesign
import PlumbRender
import SwiftUI

/// The Settings window (APP_DESIGN §4.5.21): a toolbar of panes, like Mail and Safari. The host adds it as the app's
/// `Settings` scene, which gives ⌘, and the App menu's "Settings…". The window reopens on the pane it was left on;
/// `SettingsPane.show(opening:)` takes it to another one.
public struct SettingsView: View {
    @AppStorage(SettingsPane.storageKey) private var lastPane = SettingsPane.general.rawValue
    @Environment(\.motionPolicy) private var motionPolicy
    @State private var checks: ChecksCatalogueModel
    @State private var intelligence: IntelligenceModel
    @State private var repositories: RepositoriesModel
    @State private var annotations: AnnotationsSettingsModel
    @State private var notifications: NotificationsSettingsModel
    @State private var advanced: AdvancedSettingsModel
    private let environment: ShellEnvironment?

    /// `environment` is the app's, so the Checks pane can ask plumbd for its packs; without it (a preview) that pane
    /// says Plumb can't be reached.
    public init(environment: ShellEnvironment? = nil) {
        _checks = State(initialValue: ChecksCatalogueModel(backend: environment?.backend))
        _intelligence = State(initialValue: IntelligenceModel(backend: environment?.backend))
        _repositories = State(initialValue: RepositoriesModel(backend: environment?.backend))
        _annotations = State(initialValue: AnnotationsSettingsModel(backend: environment?.backend))
        _notifications = State(initialValue: NotificationsSettingsModel.system(backend: environment?.backend))
        _advanced = State(initialValue: AdvancedSettingsModel(backend: environment?.backend))
        self.environment = environment
    }

    private var selection: Binding<SettingsPane> {
        Binding(get: { SettingsPane(rawValue: lastPane) ?? .general }, set: { lastPane = $0.rawValue })
    }

    public var body: some View {
        TabView(selection: selection) {
            ForEach(SettingsPane.allCases) { pane in
                Tab(value: pane) {
                    SettingsPaneView(
                        pane: pane, checks: checks, intelligence: intelligence, repositories: repositories, annotations: annotations,
                        notifications: notifications, advanced: advanced, environment: environment
                    )
                } label: {
                    Label { Text(pane.title) } icon: { Image(systemName: pane.symbolName) }
                }
            }
        }
        // No resize or cross-fade under Reduce Motion.
        .transaction { if motionPolicy.reduces { $0.animation = nil } }
        // Esc closes the window, as it does for a panel.
        .onExitCommand { NSApp.keyWindow?.performClose(nil) }
    }
}

/// One pane, a fixed width and the height its content needs (the window follows it when the pane changes).
public struct SettingsPaneView: View {
    let pane: SettingsPane
    let checks: ChecksCatalogueModel
    let intelligence: IntelligenceModel
    let repositories: RepositoriesModel
    let annotations: AnnotationsSettingsModel
    let notifications: NotificationsSettingsModel
    let advanced: AdvancedSettingsModel
    let environment: ShellEnvironment?

    public init(pane: SettingsPane) {
        self.init(
            pane: pane, checks: ChecksCatalogueModel(backend: nil), intelligence: IntelligenceModel(backend: nil),
            repositories: RepositoriesModel(backend: nil), annotations: AnnotationsSettingsModel(backend: nil),
            notifications: NotificationsSettingsModel.system(backend: nil),
            advanced: AdvancedSettingsModel(backend: nil), environment: nil
        )
    }

    init(
        pane: SettingsPane, checks: ChecksCatalogueModel, intelligence: IntelligenceModel, repositories: RepositoriesModel,
        annotations: AnnotationsSettingsModel, notifications: NotificationsSettingsModel,
        advanced: AdvancedSettingsModel, environment: ShellEnvironment?
    ) {
        self.pane = pane
        self.notifications = notifications
        self.advanced = advanced
        self.environment = environment
        self.checks = checks
        self.intelligence = intelligence
        self.repositories = repositories
        self.annotations = annotations
    }

    public var body: some View {
        if pane == .checks {
            // Two lists side by side, not a form: packs on the left, the selected pack's checks on the right.
            ChecksPane(model: checks)
        } else if pane == .intelligence {
            IntelligencePane(model: intelligence)
        } else if pane == .agentsAPI {
            AgentsCommandLinePane()
        } else if pane == .annotations {
            AnnotationsSettingsPane(model: annotations)
        } else if pane == .notifications {
            NotificationsSettingsPane(model: notifications)
        } else if pane == .privacy {
            PrivacySettingsPane(environment: environment)
        } else if pane == .advanced {
            AdvancedSettingsPane(model: advanced)
        } else if pane == .repositories {
            // Mail's Accounts layout: the repositories on the left, the selected one's settings on the right.
            RepositoriesPane(model: repositories)
        } else {
            form
        }
    }

    private var form: some View {
        Form {
            if pane == .general {
                GeneralSettingsControls()
            }
            if !pane.plannedSections.isEmpty {
                ComingLaterSections(pane: pane)
            }
        }
        .formStyle(.grouped)
        .frame(width: SettingsPaneView.width)
        .settingsPaneHeight()
    }
}

extension SettingsPaneView {
    /// Wide enough that every toolbar tab shows without the overflow chevron, as Safari's Settings shows all of its own.
    /// Measured on the running app with nine tabs (the Accessibility tree of the toolbar, 2026-11-28): the tabs end at
    /// 701 of 780 points, so a tenth tab of a similar width still fits only if this grows by about 80. Re-measure when a
    /// pane is added. Never wider than the screen allows.
    static var width: CGFloat {
        let wanted: CGFloat = 780
        guard let screen = NSScreen.main?.visibleFrame.width else { return wanted }
        return min(wanted, screen - 80)
    }
}

/// What the pane will hold, as text (no controls): each section's name with what is in it, under one calm note.
struct ComingLaterSections: View {
    let pane: SettingsPane

    var body: some View {
        Section {
            ForEach(pane.plannedSections) { section in
                VStack(alignment: .leading, spacing: 2) {
                    Text(section.title)
                    Text(section.about)
                        .font(.callout)
                        .foregroundStyle(.secondary)
                }
                .accessibilityElement(children: .combine)
            }
        } header: {
            // The task that builds it is for people reading the code, not the screen: it is in the tooltip.
            Text(ShellText.settings("settings.comingLater"))
                .help(Text(ShellText.settings("settings.comingLater.help")))
        }
    }
}


extension SettingsPaneView {
    /// The tallest a pane may be: the screen's visible height less the window's title bar and toolbar. Beyond it the
    /// pane scrolls inside the window; a shorter pane keeps the height its content needs, as in Mail and Xcode.
    static func cappedHeight(content: CGFloat, screenVisibleHeight: CGFloat) -> CGFloat {
        let chrome: CGFloat = 110
        return min(content, max(240, screenVisibleHeight - chrome))
    }
}

/// Sizes a pane to its content, never past the screen, and scrolls it when it is taller. One place for every pane.
private struct SettingsPaneHeight: ViewModifier {
    @State private var contentHeight: CGFloat = 0

    func body(content: Content) -> some View {
        ScrollView {
            content
                .fixedSize(horizontal: false, vertical: true)
                .onGeometryChange(for: CGFloat.self) { $0.size.height } action: { contentHeight = $0 }
        }
        .scrollBounceBehavior(.basedOnSize)
        .frame(height: contentHeight > 0 ? SettingsPaneView.cappedHeight(
            content: contentHeight, screenVisibleHeight: NSScreen.main?.visibleFrame.height ?? .greatestFiniteMagnitude
        ) : nil)
    }
}

extension View {
    /// The pane is as tall as its content, up to the screen's visible height, then scrolls.
    func settingsPaneHeight() -> some View { modifier(SettingsPaneHeight()) }
}
