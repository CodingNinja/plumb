import Foundation
import PlumbRender
import SwiftUI
import Testing
@testable import Plumb

@Suite("Reader window: appearance launch arguments")
struct ReaderAppearanceOptionsTests {
    @Test func noArgumentsChangeNothing() {
        let options = ReaderAppearanceOptions.parse(arguments: ["Plumb"])
        #expect(options.colorScheme == nil)
        #expect(options.windowSize == nil)
        #expect(options.freshReader == false)
        #expect(options.overrides.increaseContrast == nil)
        #expect(options.overrides.reduceTransparency == nil)
    }

    @Test func everyArgumentIsRead() {
        let options = ReaderAppearanceOptions.parse(arguments: [
            "Plumb", "-PlumbAppearance", "dark", "-PlumbIncreaseContrast", "-PlumbReduceTransparency",
            "-PlumbWindowSize", "960x640", "-PlumbFreshReader",
        ])
        #expect(options.colorScheme == .dark)
        #expect(options.overrides.increaseContrast == true)
        #expect(options.overrides.reduceTransparency == true)
        #expect(options.windowSize == CGSize(width: 960, height: 640))
        #expect(options.freshReader)
    }

    @Test func badValuesAreIgnored() {
        let options = ReaderAppearanceOptions.parse(arguments: ["Plumb", "-PlumbAppearance", "sepia", "-PlumbWindowSize", "wide", "-PlumbWindowSize"])
        #expect(options.colorScheme == nil)
        #expect(options.windowSize == nil)
    }

    @Test func theEphemeralPositionStoreKeepsPositionsPerDocument() {
        let store = EphemeralReadingPositionStore()
        #expect(store.position(repoID: "r", docUID: "d_1") == nil)
        let position = ReadingPosition(sourceOffset: 12, contentOid: "o", savedAt: Date(timeIntervalSince1970: 0))
        store.save(position, repoID: "r", docUID: "d_1")
        #expect(store.position(repoID: "r", docUID: "d_1") == position)
        #expect(store.position(repoID: "r", docUID: "d_2") == nil)
    }
}
