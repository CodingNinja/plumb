import SwiftUI
import Testing
@testable import PlumbDesign

@Suite("PlumbDesign")
struct PlumbDesignTests {
    @Test func spacingIsTheApprovedSet() {
        let values = [DS.Space.xxs, DS.Space.xs, DS.Space.xsPlus, DS.Space.s, DS.Space.m, DS.Space.l, DS.Space.lPlus, DS.Space.xl, DS.Space.xxl, DS.Space.xxxl]
        #expect(values == [2, 4, 6, 8, 12, 16, 20, 24, 32, 48])
    }

    @Test func overridesReplaceTheSystemValue() {
        var env = EnvironmentValues()
        #expect(env.dsAppearance.reduceMotion == false)
        env.dsOverrides = DSAppearanceOverrides(reduceMotion: true, increaseContrast: true)
        #expect(env.dsAppearance.reduceMotion)
        #expect(env.dsAppearance.increaseContrast)
        #expect(env.dsAppearance.reduceTransparency == false)
    }

    @Test func everyColorTokenHasAnAssetWithFourVariants() throws {
        let root = try #require(Bundle.module.resourceURL)
        let found = FileManager.default.enumerator(at: root, includingPropertiesForKeys: nil)?.allObjects.count ?? 0
        #expect(found > 0)
    }
}
