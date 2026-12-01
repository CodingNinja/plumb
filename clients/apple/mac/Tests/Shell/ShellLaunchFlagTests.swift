import Testing
@testable import Plumb

/// `-PlumbOpenMenuBarPanel YES` (UI tests) opens the menu bar panel's content in a window, once.
@MainActor
@Suite("Launch flags")
struct ShellLaunchFlagTests {
    @Test func flagValues() {
        #expect(ShellAppModel.flag("-PlumbOpenMenuBarPanel", in: ["Plumb", "-PlumbOpenMenuBarPanel", "YES"]))
        #expect(ShellAppModel.flag("-PlumbOpenMenuBarPanel", in: ["Plumb", "-PlumbOpenMenuBarPanel", "true"]))
        #expect(ShellAppModel.flag("-PlumbOpenMenuBarPanel", in: ["Plumb", "-PlumbOpenMenuBarPanel", "1"]))
        #expect(!ShellAppModel.flag("-PlumbOpenMenuBarPanel", in: ["Plumb", "-PlumbOpenMenuBarPanel", "NO"]))
        #expect(!ShellAppModel.flag("-PlumbOpenMenuBarPanel", in: ["Plumb", "-PlumbOpenMenuBarPanel"]))
        #expect(!ShellAppModel.flag("-PlumbOpenMenuBarPanel", in: ["Plumb"]))
    }

    @Test func thePanelLaunchIsTakenOnce() {
        let model = ShellAppModel(arguments: ["Plumb", "-PlumbOpenMenuBarPanel", "YES"], managesConnection: false)
        #expect(model.takeMenuBarPanelLaunch())
        #expect(!model.takeMenuBarPanelLaunch())
        let plain = ShellAppModel(arguments: ["Plumb"], managesConnection: false)
        #expect(!plain.takeMenuBarPanelLaunch())
    }
}
