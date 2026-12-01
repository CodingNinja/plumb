import Foundation
@testable import PlumbShell
import Testing

@Suite("LinkOpenPreference")
struct LinkOpenPreferenceTests {
    private func suite() -> UserDefaults {
        let name = "plumb.test.\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: name)!
        defaults.removePersistentDomain(forName: name)
        return defaults
    }

    @Test func theContractNamesAreFixed() {
        #expect(LinkOpenPreference.key == "reader.openLinksIn")
        #expect(LinkOpenPreference.allCases.map(\.rawValue) == ["sameTab", "newTab", "newWindow"])
    }

    @Test func defaultsToTheSameTab() {
        #expect(LinkOpenPreference.default == .sameTab)
        #expect(LinkOpenPreference.current(in: suite()) == .sameTab)
    }

    @Test func persistsAndReadsBackThroughTheAppStorageKey() {
        let defaults = suite()
        for value in LinkOpenPreference.allCases {
            defaults.set(value.rawValue, forKey: LinkOpenPreference.key)
            #expect(defaults.string(forKey: "reader.openLinksIn") == value.rawValue)
            #expect(LinkOpenPreference.current(in: defaults) == value)
        }
    }

    @Test func anUnknownStoredValueReadsAsTheDefault() {
        let defaults = suite()
        defaults.set("sideways", forKey: LinkOpenPreference.key)
        #expect(LinkOpenPreference.current(in: defaults) == .sameTab)
    }
}
