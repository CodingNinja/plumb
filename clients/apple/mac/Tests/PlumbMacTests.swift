import Foundation
import PlumbCore
import Testing

@Suite("Plumb (Mac)")
struct PlumbMacTests {
    /// SwiftPM cannot compile String Catalogs; xcodebuild can, so plural rendering is verified here (APP_DESIGN §8.10).
    @Test func documentCountPluralsRenderFromTheCatalog() {
        #expect(String(localized: PlumbText.documentCount(1)) == "1 document")
        #expect(String(localized: PlumbText.documentCount(3)) == "3 documents")
    }

    @Test func debugBuildHasNoCloudMirror() {
        #expect(FeatureFlags.cloudMirror == false)
    }

    @Test func plumbdLivesInContentsHelpers() throws {
        let app = try #require(Bundle.main.bundleURL.pathExtension == "app" ? Bundle.main.bundleURL : nil as URL?)
        let helpers = app.appendingPathComponent("Contents/Helpers")
        #expect(FileManager.default.fileExists(atPath: helpers.appendingPathComponent("plumbd").path))
    }
}
