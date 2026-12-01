import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import Testing

/// Every generated value maps to the DS case of the same name; values a newer daemon adds map to the neutral case.
@Suite("Presentation mapping")
struct PresentationMappingTests {
    /// snake_case wire value -> camelCase case name.
    private func camel(_ raw: String) -> String {
        let parts = raw.split(separator: "_")
        return parts.enumerated().map { $0.offset == 0 ? String($0.element) : $0.element.prefix(1).uppercased() + $0.element.dropFirst() }.joined()
    }

    private let future = "from_a_newer_daemon"

    /// mp-02 added the wire value `unknown` ("not computed", decisions/mp-02-not-computed.md) to Basis, IntentFamily,
    /// AuthorityLabel and Lifecycle. It is deliberately not a design-system case (decisions/lead-50-unknown-wire-values.md):
    /// the same-name check below covers every other value, and each test then pins what `unknown` maps to.
    private func known<T: RawRepresentable & Equatable>(_ all: [T]) -> [T] where T.RawValue == String {
        all.filter { $0.rawValue != "unknown" }
    }

    @Test func basis() {
        for value in known(Basis.allKnown) {
            #expect(DSBasis(value).rawValue == camel(value.rawValue))
        }
        #expect(Set(known(Basis.allKnown).map(DSBasis.init)) == Set(DSBasis.allCases))
        #expect(Basis.allKnown.contains(.unknown))
        #expect(DSBasis(.unknown) == .hypothesis)
        #expect(DSBasis(Basis(rawValue: future)) == .hypothesis)
    }

    @Test func severity() {
        for value in Severity.allKnown {
            #expect(DSSeverity(value).rawValue == camel(value.rawValue))
        }
        #expect(Set(Severity.allKnown.map(DSSeverity.init)) == Set(DSSeverity.allCases))
        #expect(DSSeverity(Severity(rawValue: future)) == .info)
    }

    @Test func freshness() {
        for value in FreshnessBand.allKnown {
            #expect(DSFreshnessBand(value).rawValue == camel(value.rawValue))
        }
        #expect(Set(FreshnessBand.allKnown.map(DSFreshnessBand.init)) == Set(DSFreshnessBand.allCases))
        #expect(DSFreshnessBand(FreshnessBand(rawValue: future)) == .unknown)
    }

    @Test func validity() {
        for value in ValidityState.allKnown {
            #expect(DSValidity(value).rawValue == camel(value.rawValue))
        }
        #expect(Set(ValidityState.allKnown.map(DSValidity.init)) == Set(DSValidity.allCases))
        #expect(DSValidity(ValidityState(rawValue: future)) == .unknown)
    }

    @Test func authority() {
        for value in known(AuthorityLabel.allKnown) {
            #expect(DSAuthority(value)?.rawValue == camel(value.rawValue))
        }
        #expect(Set(known(AuthorityLabel.allKnown).compactMap(DSAuthority.init)) == Set(DSAuthority.allCases).subtracting([.contested]))
        #expect(AuthorityLabel.allKnown.contains(.unknown))
        #expect(DSAuthority(.unknown) == nil)
        #expect(DSAuthority(AuthorityLabel(rawValue: future)) == nil)
        let contested = AuthorityInfo(label: .current, basis: .inferred, contested: true, why: [])
        #expect(DSAuthority(contested) == .contested)
        #expect(DSAuthority(AuthorityInfo(label: .proposal, basis: .inferred, contested: false, why: [])) == .proposal)
    }

    @Test func claimState() {
        for value in ClaimStatus.allKnown {
            #expect(DSClaimState(value).rawValue == camel(value.rawValue))
        }
        #expect(Set(ClaimStatus.allKnown.map(DSClaimState.init)) == Set(DSClaimState.allCases))
        #expect(DSClaimState(.refuted) == .refuted)
        #expect(DSClaimState(ClaimStatus(rawValue: future)) == .unsupported)
    }

    @Test func intentFamily() {
        for value in known(IntentFamily.allKnown) {
            #expect(DSIntentFamily(value).rawValue == camel(value.rawValue))
        }
        #expect(Set(known(IntentFamily.allKnown).map(DSIntentFamily.init)) == Set(DSIntentFamily.allCases))
        #expect(IntentFamily.allKnown.contains(.unknown))
        #expect(DSIntentFamily(.unknown) == .other)
        #expect(DSIntentFamily(IntentFamily(rawValue: future)) == .other)
    }

    @Test func lifecycle() {
        for value in known(Lifecycle.allKnown) {
            #expect(DSLifecycle(value)?.rawValue == camel(value.rawValue))
        }
        #expect(Set(known(Lifecycle.allKnown).compactMap(DSLifecycle.init)) == Set(DSLifecycle.allCases))
        #expect(Lifecycle.allKnown.contains(.unknown))
        #expect(DSLifecycle(.unknown) == nil)
        #expect(DSLifecycle(Lifecycle(rawValue: future)) == nil)
    }

    @Test func livingReferencesAndDiffs() {
        for value in LinkStatus.allKnown {
            // Every known status is classified on purpose; none falls through to the default.
            let state = LivingReferenceState(value)
            #expect(LivingReferenceState.allCases.contains(state))
        }
        #expect(LivingReferenceState(.ok) == .resolved)
        #expect(LivingReferenceState(.missingAnchor) == .broken)
        #expect(LivingReferenceState(.externalUnchecked) == .unchecked)
        #expect(LivingReferenceState(LinkStatus(rawValue: future)) == .unchecked)
        for value in SectionChangeKind.allKnown {
            #expect(RenderOverlay.DiffChange(value).rawValue == value.rawValue)
        }
    }
}
