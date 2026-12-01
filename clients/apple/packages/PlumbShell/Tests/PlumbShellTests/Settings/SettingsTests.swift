import Foundation
import PlumbClient
import PlumbShellTestSupport
@testable import PlumbShell
import Testing

@MainActor
private final class FakeLoginItem: LoginItemControlling {
    var status: LoginItemStatus
    var refuses = false
    var openedSettings = 0

    init(_ status: LoginItemStatus) {
        self.status = status
    }

    struct Refused: Error {}

    func register() throws {
        if refuses { throw Refused() }
        status = .on
    }

    func unregister() throws {
        if refuses { throw Refused() }
        status = .off
    }

    func openSystemSettings() { openedSettings += 1 }
}

@MainActor
@Suite("Settings")
struct SettingsTests {
    @Test func panesFollowTheSpecOrderAndAreDistinct() {
        #expect(SettingsPane.allCases.map(\.rawValue) == [
            "general", "repositories", "intelligence", "notifications", "agentsAPI", "annotations", "checks", "privacy", "advanced",
        ])
        #expect(Set(SettingsPane.allCases.map(\.symbolName)).count == SettingsPane.allCases.count)
        #expect(SettingsPane.allCases.filter { !$0.hasControls }.allSatisfy { !$0.plannedSections.isEmpty })
        #expect(SettingsPane.general.plannedSections.isEmpty, "every General option is a real control")
        #expect(SettingsPane.allCases.filter(\.hasControls) == [
            .general, .repositories, .intelligence, .notifications, .agentsAPI, .annotations, .checks,
        ])
    }

    @Test func theFixtureBackendAnswersTheAnnotationOpsFromItsStubsAndRecordsWrites() async throws {
        let backend = try FixtureShellBackend(fixtures: DemoFixtures.locate(), clock: ManualClock(), eventInterval: .seconds(2))
        let exported = LedgerExportResult(path: "/tmp/ledger.jsonl", bytes: 10, rows: 2, repos: 1)
        backend.stubAnnotations(ledgerExport: exported)
        let meta = WriteMetaFactory().newWrite()
        let params = LedgerExportParams(path: "/tmp/ledger.jsonl", meta: meta)
        #expect(try await backend.ledgerExport(params) == exported)
        #expect(backend.writes == [.ledgerExport(params)])
        await #expect(throws: (any Error).self) { try await backend.annotationsStatus(AnnotationsStatusParams(repoID: "r")) }
    }

    @Test func showingAPaneSetsWhereTheWindowReopens() {
        #expect(SettingsPane.storageKey == "settings.lastPane")
        let name = "plumb.test.\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: name)!
        defaults.set(SettingsPane.privacy.rawValue, forKey: SettingsPane.storageKey)
        #expect(SettingsPane(rawValue: defaults.string(forKey: SettingsPane.storageKey) ?? "") == .privacy)
        defaults.removePersistentDomain(forName: name)
    }

    @Test func launchAtLoginFollowsTheSystem() {
        let service = FakeLoginItem(.off)
        let model = LaunchAtLoginModel(service: service)
        #expect(!model.isOn)
        model.setEnabled(true)
        #expect(model.isOn && model.status == .on && !model.failed)
        service.status = .off // switched off in System Settings
        model.refresh()
        #expect(!model.isOn)
    }

    @Test func launchAtLoginNeedingApprovalShowsOnAndOffersSystemSettings() {
        let service = FakeLoginItem(.needsApproval)
        let model = LaunchAtLoginModel(service: service)
        #expect(model.isOn && model.status == .needsApproval)
        model.openSystemSettings()
        #expect(service.openedSettings == 1)
    }

    @Test func aRefusedChangeLeavesTheToggleWhereTheSystemIs() {
        let service = FakeLoginItem(.off)
        service.refuses = true
        let model = LaunchAtLoginModel(service: service)
        model.setEnabled(true)
        #expect(!model.isOn && model.failed)
        service.refuses = false
        model.setEnabled(true)
        #expect(model.isOn && !model.failed)
        #expect(!LaunchAtLoginModel(service: FakeLoginItem(.unavailable)).isAvailable)
    }

    @Test func editorsAreOnlyThoseInstalledAndAutomaticIsTheSystemsChoice() throws {
        let installed: [String: URL] = [
            "com.microsoft.VSCode": URL(fileURLWithPath: "/Applications/Visual Studio Code.app"),
            "dev.zed.Zed": URL(fileURLWithPath: "/Applications/Zed.app"),
        ]
        let resolve: EditorPreference.Resolver = { installed[$0] }
        let apps = EditorPreference.installed(resolve: resolve, name: { $0.deletingPathExtension().lastPathComponent })
        #expect(apps.map(\.name) == ["Visual Studio Code", "Zed"])

        let name = "plumb.test.\(UUID().uuidString)"
        let defaults = try #require(UserDefaults(suiteName: name))
        defer { defaults.removePersistentDomain(forName: name) }
        #expect(EditorPreference.appURL(defaults: defaults, resolve: resolve) == nil, "nothing chosen: the system's choice")
        defaults.set("dev.zed.Zed", forKey: EditorPreference.defaultsKey)
        #expect(EditorPreference.appURL(defaults: defaults, resolve: resolve) == installed["dev.zed.Zed"])
        defaults.set("com.apple.dt.Xcode", forKey: EditorPreference.defaultsKey)
        #expect(EditorPreference.appURL(defaults: defaults, resolve: resolve) == nil, "no longer installed: the system's choice")
        defaults.set("not.an.editor", forKey: EditorPreference.defaultsKey)
        #expect(EditorPreference.appURL(defaults: defaults, resolve: { _ in URL(fileURLWithPath: "/x") }) == nil)
        defaults.set(EditorPreference.automatic, forKey: EditorPreference.defaultsKey)
        #expect(EditorPreference.appURL(defaults: defaults, resolve: resolve) == nil)
    }

    // MARK: General options

    private func freshDefaults() -> (UserDefaults, () -> Void) {
        let name = "plumb.test.\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: name)!
        return (defaults, { defaults.removePersistentDomain(forName: name) })
    }

    @Test func readerPreferencesDefaultToTechnicalAtFifteenAndClampToTheSteps() {
        let (defaults, cleanUp) = freshDefaults()
        defer { cleanUp() }
        #expect(ReaderPreferences.style(in: defaults) == .technical)
        #expect(ReaderPreferences.textSize(in: defaults) == 15)
        ReaderPreferences.setStyle(.editorial, in: defaults)
        ReaderPreferences.setTextSize(40, in: defaults)
        #expect(ReaderPreferences.style(in: defaults) == .editorial)
        #expect(ReaderPreferences.textSize(in: defaults) == 21)
        ReaderPreferences.setTextSize(2, in: defaults)
        #expect(ReaderPreferences.textSize(in: defaults) == 13)
        defaults.set(16.4, forKey: ReaderPreferences.textSizeKey)
        #expect(ReaderPreferences.textSize(in: defaults) == 16, "a stored fraction reads as a whole step")
        defaults.set("nonsense", forKey: ReaderPreferences.styleKey)
        #expect(ReaderPreferences.style(in: defaults) == .technical)
        let context = ReaderPreferences.context(in: defaults)
        #expect(context.baseSize == 16 && context.style == .technical)
    }

    @Test func appearanceIsSystemUnlessChosen() {
        let (defaults, cleanUp) = freshDefaults()
        defer { cleanUp() }
        #expect(AppearancePreference.stored(in: defaults) == .system)
        #expect(AppearancePreference.system.nsAppearance == nil)
        defaults.set("dark", forKey: AppearancePreference.key)
        #expect(AppearancePreference.stored(in: defaults) == .dark)
        #expect(AppearancePreference.dark.nsAppearance?.name == .darkAqua)
        #expect(AppearancePreference.light.nsAppearance?.name == .aqua)
        defaults.set("sepia", forKey: AppearancePreference.key)
        #expect(AppearancePreference.stored(in: defaults) == .system)
    }

    @Test func newWindowsOpenOnTheChosenScreenInTheSameRepositoryAndBranch() {
        let (defaults, cleanUp) = freshDefaults()
        defer { cleanUp() }
        let current = WindowRoute(repo: .repo(id: "r1"), scope: .branch(name: "dev"), destination: .timeline)
        #expect(current.openingOnStartScreen(defaults: defaults).destination == .today, "Today unless chosen")
        defaults.set(StartScreen.decisions.rawValue, forKey: StartScreen.key)
        let opened = current.openingOnStartScreen(defaults: defaults)
        #expect(opened == WindowRoute(repo: .repo(id: "r1"), scope: .branch(name: "dev"), destination: .decisions))
        #expect(WindowRoute(repo: .all).openingOnStartScreen(defaults: defaults) == WindowRoute(repo: .all), "All repositories shows Today only")
        #expect(StartScreen.allCases.count == SidebarDestination.rows.count)
        #expect(Set(StartScreen.allCases.map(\.destination)) == Set(SidebarDestination.rows))
    }

    @Test func keepRunningOnlyAppliesWhileTheMenuBarIconIsShown() {
        let (defaults, cleanUp) = freshDefaults()
        defer { cleanUp() }
        #expect(!ShellPreferences.quitsAfterLastWindowCloses(defaults: defaults), "default: stays open")
        defaults.set(false, forKey: ShellPreferences.keepRunningKey)
        #expect(ShellPreferences.quitsAfterLastWindowCloses(defaults: defaults), "icon shown, keep running off: quits")
        defaults.set(false, forKey: ShellPreferences.showInMenuBarKey)
        #expect(!ShellPreferences.keepRunningApplies(defaults: defaults))
        #expect(!ShellPreferences.quitsAfterLastWindowCloses(defaults: defaults), "no icon: stays in the Dock like Mail")
    }

    @Test func aChosenEditorIsStoredByBundleIdWhenKnownElsewhereByPath() {
        let (defaults, cleanUp) = freshDefaults()
        defer { cleanUp() }
        let zed = URL(fileURLWithPath: "/Applications/Zed.app")
        #expect(EditorPreference.storedValue(forChosen: zed, bundleID: "dev.zed.Zed") == "dev.zed.Zed")
        let other = URL(fileURLWithPath: "/Applications/Nova.app")
        let stored = EditorPreference.storedValue(forChosen: other, bundleID: "com.panic.Nova")
        #expect(stored == "path:/Applications/Nova.app" && EditorPreference.chosenURL(stored) == other)
        #expect(EditorPreference.chosenURL("dev.zed.Zed") == nil && EditorPreference.chosenURL(EditorPreference.automatic) == nil)
        defaults.set(stored, forKey: EditorPreference.defaultsKey)
        #expect(EditorPreference.appURL(defaults: defaults, exists: { _ in true }) == other)
        #expect(EditorPreference.appURL(defaults: defaults, exists: { _ in false }) == nil, "an app that was deleted reads as Automatic")
    }
}
