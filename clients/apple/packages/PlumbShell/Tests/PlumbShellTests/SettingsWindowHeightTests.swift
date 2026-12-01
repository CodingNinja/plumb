import Testing
@testable import PlumbShell

@Suite struct SettingsWindowHeightTests {
    @Test func tallPaneIsCappedToTheScreenAndShortPaneKeepsItsHeight() {
        #expect(SettingsPaneView.cappedHeight(content: 3000, screenVisibleHeight: 800) < 800)
        #expect(SettingsPaneView.cappedHeight(content: 300, screenVisibleHeight: 800) == 300)
    }
}
