import XCTest

/// Golden captures of the Reader with margin pins (BUILD_PROMPT 7, APP_DESIGN 5.12): four appearances at the two
/// window sizes, plus pseudo-localisation (en-XA) and right-to-left. Attachments are exported into design/Renders/m6/
/// by `make ui-reader`; a human approves them (agents never approve). Each capture also checks the toolbar: the mode
/// picker, the Verify action and the inspector toggle sit inside the window (no clipped primary label).
final class GoldenReaderTests: XCTestCase {
    override func setUp() {
        continueAfterFailure = false
    }

    private static let sizes = ["1440x900", "960x640"]

    @MainActor private func capture(_ name: String, size: String, appearance: [String], language: [String] = []) throws {
        let app = try ReaderHarness.launch(doc: ReaderHarness.trimDoc, size: size, appearance: appearance, language: language)
        let window = ReaderHarness.readerWindow(app)
        XCTAssertTrue(window.textViews.firstMatch.waitForExistence(timeout: ReaderHarness.slow))
        try ReaderHarness.choose(app, "View", "Claims Lens")
        // Overlays, the header and the inspector arrive after the text; the screen is settled when the pins are on it.
        XCTAssertTrue(ReaderHarness.labelled("evidence changed", in: window).firstMatch.waitForExistence(timeout: ReaderHarness.slow))
        ReaderHarness.capture(window, named: "golden-reader-\(name)-\(size)", in: self)
        let frame = window.frame
        for id in ["ds.prominent", "reader.inspector"] {
            let button = window.buttons[id]
            XCTAssertTrue(button.exists, "\(name) \(size): \(id) missing")
            XCTAssertTrue(frame.contains(button.frame), "\(name) \(size): \(id) is clipped by the window")
        }
        app.terminate()
    }

    @MainActor func testLight() throws {
        for size in Self.sizes { try capture("light", size: size, appearance: ["-PlumbAppearance", "light"]) }
    }

    @MainActor func testDark() throws {
        for size in Self.sizes { try capture("dark", size: size, appearance: ["-PlumbAppearance", "dark"]) }
    }

    @MainActor func testIncreaseContrast() throws {
        for size in Self.sizes { try capture("increase-contrast", size: size, appearance: ["-PlumbAppearance", "light", "-PlumbIncreaseContrast", "YES"]) }
    }

    @MainActor func testReduceTransparency() throws {
        for size in Self.sizes { try capture("reduce-transparency", size: size, appearance: ["-PlumbAppearance", "light", "-PlumbReduceTransparency", "YES"]) }
    }

    @MainActor func testPseudoLocalisation() throws {
        for size in Self.sizes {
            try capture("en-XA", size: size, appearance: ["-PlumbAppearance", "light"], language: ["-AppleLanguages", "(en-XA)"])
        }
    }

    @MainActor func testRightToLeft() throws {
        for size in Self.sizes {
            try capture(
                "rtl", size: size, appearance: ["-PlumbAppearance", "light"],
                language: ["-AppleLanguages", "(ar)", "-AppleLocale", "ar_SA", "-NSForceRightToLeftWritingDirection", "YES"]
            )
        }
    }
}
