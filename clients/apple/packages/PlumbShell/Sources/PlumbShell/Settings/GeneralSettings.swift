import AppKit
import PlumbDesign
import PlumbRender
import SwiftUI
import UniformTypeIdentifiers

/// One setting: its name and, under it, what it does in a short plain sentence (how System Settings lays out a row),
/// then the control. VoiceOver reads the control with the name as its label and the sentence as its hint, so the
/// visible sentence is not read twice. Every control passed in carries the name as its own (hidden) label: a second
/// `.accessibilityLabel` here made VoiceOver say it twice ("Appearance, Appearance").
struct SettingRow<Control: View>: View {
    let title: LocalizedStringResource
    let about: LocalizedStringResource
    @ViewBuilder var control: Control

    var body: some View {
        LabeledContent {
            control
                .accessibilityHint(Text(about))
        } label: {
            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                Text(about)
                    .font(.callout)
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .accessibilityHidden(true)
        }
    }
}

/// The General pane. Every option here is a real control and each change applies at once.
struct GeneralSettingsControls: View {
    @AppStorage(AppearancePreference.key) private var appearance: AppearancePreference = .system
    @AppStorage(ReaderPreferences.styleKey) private var readerStyle: RenderContext.Style = .technical
    @AppStorage(ReaderPreferences.textSizeKey) private var textSize = Double(ReaderPreferences.defaultTextSize)
    @AppStorage(StartScreen.key) private var startScreen: StartScreen = .today
    /// The stored profile: the screens in "Open new windows on" are named as the sidebar names them (`PageNames`).
    @AppStorage(ProfileDefaults.key) private var profileRaw = UserProfile.fallback.rawValue
    @AppStorage(LinkOpenPreference.key) private var openLinksIn: LinkOpenPreference = .default
    @AppStorage(EditorPreference.defaultsKey) private var editor = EditorPreference.automatic
    @AppStorage(ShellPreferences.showInMenuBarKey) private var showInMenuBar = true
    @AppStorage(ShellPreferences.keepRunningKey) private var keepRunning = true
    @State private var login = LaunchAtLoginModel()
    @State private var editors = EditorPreference.installed()

    private static let chooseTag = "choose"

    var body: some View {
        ProfileSettingsSection()

        Section {
            SettingRow(title: ShellText.settings("settings.appearance"), about: ShellText.settings("settings.appearance.about")) {
                Picker(selection: $appearance) {
                    ForEach(AppearancePreference.allCases) { choice in
                        Text(choice.title).tag(choice)
                    }
                } label: {
                    Text(ShellText.settings("settings.appearance"))
                }
                .labelsHidden()
                .pickerStyle(.menu)
                .fixedSize()
            }
            SettingRow(title: ShellText.settings("settings.readerStyle"), about: ShellText.settings("settings.readerStyle.about")) {
                Picker(selection: $readerStyle) {
                    ForEach(RenderContext.Style.allCases, id: \.self) { style in
                        Text(verbatim: style.localizedName).tag(style)
                    }
                } label: {
                    Text(ShellText.settings("settings.readerStyle"))
                }
                .labelsHidden()
                .pickerStyle(.menu)
                .fixedSize()
            }
            SettingRow(title: ShellText.settings("settings.textSize"), about: ShellText.settings("settings.textSize.about")) {
                textSizeControl
            }
            samplePreview
        } header: {
            Text(ShellText.settings("settings.section.look"))
        }

        Section {
            SettingRow(title: ShellText.settings("settings.startScreen"), about: ShellText.settings("settings.startScreen.about")) {
                Picker(selection: $startScreen) {
                    ForEach(StartScreen.allCases) { screen in
                        Label { Text(PageNames.title(of: screen.destination, register: PageNames.register(profile: profileRaw))) } icon: { Image(systemName: screen.destination.symbolName) }
                            .tag(screen)
                    }
                } label: {
                    Text(ShellText.settings("settings.startScreen"))
                }
                .labelsHidden()
                .pickerStyle(.menu)
                .fixedSize()
            }
            SettingRow(title: ShellText.settings("settings.openLinksIn"), about: ShellText.settings("settings.openLinksIn.about")) {
                Picker(selection: $openLinksIn) {
                    ForEach(LinkOpenPreference.allCases, id: \.self) { choice in
                        Text(choice.title).tag(choice)
                    }
                } label: {
                    Text(ShellText.settings("settings.openLinksIn"))
                }
                .labelsHidden()
                .pickerStyle(.menu)
                .fixedSize()
            }
            SettingRow(title: ShellText.settings("settings.editor"), about: ShellText.settings("settings.editor.about")) {
                editorPicker
            }
        } header: {
            Text(ShellText.settings("settings.section.opening"))
        }

        Section {
            SettingRow(title: ShellText.settings("settings.login"), about: loginAbout) {
                HStack(spacing: 10) {
                    if login.status == .needsApproval {
                        Button { login.openSystemSettings() } label: { Text(ShellText.settings("settings.login.openSettings")) }
                    }
                    Toggle(isOn: Binding(get: { login.isOn }, set: { login.setEnabled($0) })) {
                        Text(ShellText.settings("settings.login"))
                    }
                    .labelsHidden()
                    .toggleStyle(.switch)
                    // Never an enabled-looking switch that does nothing: when the system cannot register this copy
                    // of Plumb the switch is off and dimmed, and the sentence under the name says why.
                    .disabled(!login.isAvailable)
                }
            }
            SettingRow(title: ShellText.settings("settings.showInMenuBar"), about: ShellText.settings("settings.showInMenuBar.about")) {
                Toggle(isOn: $showInMenuBar) {
                    Text(ShellText.settings("settings.showInMenuBar"))
                }
                .labelsHidden()
                .toggleStyle(.switch)
            }
            SettingRow(title: ShellText.settings("settings.keepRunning"), about: keepRunningAbout) {
                Toggle(isOn: $keepRunning) {
                    Text(ShellText.settings("settings.keepRunning"))
                }
                .labelsHidden()
                .toggleStyle(.switch)
                .disabled(!showInMenuBar)
            }
        } header: {
            Text(ShellText.settings("settings.section.startup"))
        }
        .onAppear { login.refresh() }
        .onChange(of: appearance) { _, choice in choice.apply() }
        .onReceive(NotificationCenter.default.publisher(for: NSApplication.didBecomeActiveNotification)) { _ in
            login.refresh()
            editors = EditorPreference.installed()
        }
    }

    // MARK: Reader text size

    private var textSizeControl: some View {
        HStack(spacing: 8) {
            Text(verbatim: "A").font(.system(size: 11)).foregroundStyle(.secondary).accessibilityHidden(true)
            Slider(
                value: Binding(get: { Double(ReaderPreferences.clamped(CGFloat(textSize))) }, set: { textSize = $0 }),
                in: Double(ReaderPreferences.textSizes.lowerBound) ... Double(ReaderPreferences.textSizes.upperBound),
                step: 1
            ) {
                Text(ShellText.settings("settings.textSize"))
            }
            .labelsHidden()
            .frame(width: 150)
            .accessibilityValue(Text(ShellText.settings("settings.textSize.spoken \(Int(currentSize))")))
            Text(verbatim: "A").font(.system(size: 18)).foregroundStyle(.secondary).accessibilityHidden(true)
            Text(ShellText.settings("settings.textSize.value \(Int(currentSize))"))
                .monospacedDigit()
                .foregroundStyle(.secondary)
                .frame(width: 44, alignment: .trailing)
                .accessibilityHidden(true)
        }
    }

    private var currentSize: CGFloat { ReaderPreferences.clamped(CGFloat(textSize)) }

    /// A line in the chosen style and size, so the effect shows here as well as in the documents. Its height is fixed so
    /// the window does not resize while the slider moves.
    private var samplePreview: some View {
        let typography = DSReaderTypography(baseSize: currentSize, style: readerStyle == .editorial ? .editorial : .technical)
        return Text(ShellText.settings("settings.preview"))
            .font(Font(typography.font(.body)))
            .lineLimit(1)
            .frame(maxWidth: .infinity, minHeight: 30, alignment: .leading)
            .accessibilityHidden(true)
    }

    // MARK: Editor

    private var editorSelection: Binding<String> {
        Binding(
            get: {
                if editors.contains(where: { $0.id == editor }) { return editor }
                if let url = EditorPreference.chosenURL(editor), FileManager.default.fileExists(atPath: url.path) { return editor }
                return EditorPreference.automatic
            },
            set: { value in
                if value == Self.chooseTag { chooseEditor() } else { editor = value }
            }
        )
    }

    private var editorPicker: some View {
        Picker(selection: editorSelection) {
            Text(ShellText.settings("settings.editor.automatic")).tag(EditorPreference.automatic)
            if !editors.isEmpty {
                Divider()
            }
            ForEach(editors) { app in
                Label { Text(verbatim: app.name) } icon: { Image(nsImage: Self.icon(forFile: app.url.path)) }
                    .tag(app.id)
            }
            if let url = EditorPreference.chosenURL(editor), FileManager.default.fileExists(atPath: url.path) {
                Label { Text(verbatim: EditorPreference.displayName(url)) } icon: { Image(nsImage: Self.icon(forFile: url.path)) }
                    .tag(editor)
            }
            Divider()
            Text(ShellText.settings("settings.editor.choose")).tag(Self.chooseTag)
        } label: {
            Text(ShellText.settings("settings.editor"))
        }
        .labelsHidden()
        .pickerStyle(.menu)
        .fixedSize()
    }

    /// "Choose…": any app. A sheet on the Settings window; Cancel leaves the choice as it was.
    private func chooseEditor() {
        let panel = NSOpenPanel()
        panel.allowedContentTypes = [.application]
        panel.allowsMultipleSelection = false
        panel.canChooseDirectories = false
        panel.directoryURL = URL(fileURLWithPath: "/Applications", isDirectory: true)
        panel.message = String(localized: ShellText.settings("settings.editor.choose.message"))
        panel.prompt = String(localized: ShellText.settings("settings.editor.choose.prompt"))
        let finish: (NSApplication.ModalResponse) -> Void = { response in
            if response == .OK, let url = panel.url {
                editor = EditorPreference.storedValue(forChosen: url)
            }
        }
        if let window = NSApp.keyWindow {
            panel.beginSheetModal(for: window, completionHandler: finish)
        } else {
            panel.begin(completionHandler: finish)
        }
    }

    private static func icon(forFile path: String) -> NSImage {
        let icon = NSWorkspace.shared.icon(forFile: path)
        icon.size = NSSize(width: 16, height: 16)
        return icon
    }

    // MARK: Startup sentences

    /// What the row says under its name: what it does, or why it cannot be changed.
    private var loginAbout: LocalizedStringResource {
        if login.failed { return ShellText.settings("settings.login.failed") }
        switch login.status {
        case .unavailable: return ShellText.settings("settings.login.unavailable")
        case .needsApproval: return ShellText.settings("settings.login.needsApproval")
        case .on, .off: return ShellText.settings("settings.login.about")
        }
    }

    private var keepRunningAbout: LocalizedStringResource {
        showInMenuBar ? ShellText.settings("settings.keepRunning.about") : ShellText.settings("settings.keepRunning.needsMenuBar")
    }
}

extension AppearancePreference {
    var title: LocalizedStringResource {
        switch self {
        case .system: ShellText.settings("settings.appearance.system")
        case .light: ShellText.settings("settings.appearance.light")
        case .dark: ShellText.settings("settings.appearance.dark")
        }
    }
}
