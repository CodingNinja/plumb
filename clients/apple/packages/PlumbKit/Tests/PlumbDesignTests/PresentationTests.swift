@testable import PlumbDesign
import Testing

/// The presentation vocabulary components take (Tokens/Presentation.swift).
@Suite("Presentation enums")
struct PresentationTests {
    @Test func vocabularyIsComplete() {
        #expect(DSBasis.allCases.count == 5)
        #expect(DSSeverity.allCases == [.critical, .high, .medium, .low, .info])
        #expect(DSFreshnessBand.allCases.count == 5)
        #expect(DSValidity.allCases.count == 5)
        // Six labels plus Contested.
        #expect(DSAuthority.allCases.count == 7)
        #expect(DSAuthority.allCases.contains(.contested))
        // Seven claim marker states, refuted included.
        #expect(DSClaimState.allCases.count == 7)
        #expect(DSClaimState.allCases.contains(.refuted))
        #expect(DSIntentFamily.allCases.count == 8)
        #expect(DSLifecycle.allCases.count == 7)
    }
}
