import SwiftUI
import Testing
@testable import PlumbDesign

/// MotionPolicy is the one answer to "should this animate?" (fp-55j). The static override is process-wide, so the
/// tests that set it run serialized and always put it back.
@Suite("MotionPolicy", .serialized)
struct MotionPolicyTests {
    @Test func reduceTurnsAnimationsIntoNilOrCrossfade() {
        #expect(MotionPolicy.reduce.animation(DS.Motion.strata) == nil)
        #expect(MotionPolicy.reduce.crossfaded(DS.Motion.strata) == DS.Motion.reduced)
        #expect(MotionPolicy.full.animation(DS.Motion.strata) == DS.Motion.strata)
        #expect(MotionPolicy.full.crossfaded(DS.Motion.strata) == DS.Motion.strata)
        #expect(FreshnessRing.fillAnimation(reduceMotion: true) == nil)
        #expect(FreshnessRing.fillAnimation(reduceMotion: false) != nil)
    }

    @Test func staticOverrideBeatsEverythingElse() {
        defer { MotionPolicy.override = nil }
        MotionPolicy.override = .reduce
        #expect(DS.Motion.animation(.spring) == DS.Motion.reduced)
        var env = EnvironmentValues()
        env.dsOverrides = DSAppearanceOverrides(reduceMotion: false)
        #expect(env.motionPolicy == .reduce)
        #expect(env.dsAppearance.reduceMotion)
        MotionPolicy.override = .full
        env.dsOverrides = DSAppearanceOverrides(reduceMotion: true)
        #expect(env.motionPolicy == .full)
    }

    @Test func dsOverridesBeatTheSystemSetting() {
        MotionPolicy.override = nil
        var env = EnvironmentValues()
        env.dsOverrides = DSAppearanceOverrides(reduceMotion: true)
        #expect(env.motionPolicy == .reduce)
        env.dsOverrides = DSAppearanceOverrides(reduceMotion: false)
        #expect(env.motionPolicy == .full)
        #expect(MotionPolicy.resolve(system: true, dsOverride: nil) == .reduce)
        #expect(MotionPolicy.resolve(system: false, dsOverride: nil) == .full)
    }
}
