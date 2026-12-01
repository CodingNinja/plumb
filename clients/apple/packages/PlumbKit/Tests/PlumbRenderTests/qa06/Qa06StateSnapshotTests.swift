import AppKit
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import SwiftUI
import Testing

/// qa-06: the reader's loading and failed states, in light, dark, Increase Contrast and Reduce Transparency.
@MainActor
@Suite("qa-06 state snapshots")
struct Qa06StateSnapshotTests {
    private static let size = CGSize(width: 640, height: 420)

    private func onPaper(_ view: some View) -> some View {
        view.frame(width: Self.size.width, height: Self.size.height).background(Color.ds.bgReader)
    }

    @Test func aDocumentThatCouldNotBeOpened() async {
        let message = ReaderError(kind: .unavailable).message
        await assertScreenSnapshot(
            onPaper(ReaderUnavailableView(message: message, retry: {}, locate: {})), named: "unavailable", size: Self.size, expectsText: false
        )
    }

    @Test func aModeThatCouldNotBeShown() async {
        let message = ReaderError(kind: .render).message
        await assertScreenSnapshot(
            onPaper(ReaderUnavailableView(message: message, retry: {})), named: "mode-unavailable", size: Self.size, expectsText: false
        )
    }

    @Test func loadingShowsItsSentenceFirst() async {
        await assertScreenSnapshot(onPaper(ReaderLoadingView(text: "Loading\u{2026}")), named: "loading", size: Self.size, expectsText: false)
    }
}
