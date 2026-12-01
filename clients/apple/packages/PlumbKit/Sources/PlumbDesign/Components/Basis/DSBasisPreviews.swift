import SwiftUI

#Preview("Basis grammar") {
    VStack(alignment: .leading, spacing: DS.Space.s) {
        ForEach(DSBasis.allCases, id: \.self) { DSBasisMark($0, showsLabel: true) }
        DSHypothesisMark(model: "on-device-model", promptVersion: 3, date: Date(timeIntervalSince1970: 1_792_746_000))
        ForEach(DSAuthority.allCases, id: \.self) { DSAuthorityBadge($0, successor: "ADR-7", openSuccessor: {}) }
        DSIntentLabel(family: .decision, symbol: .decision, title: "Decision", hypothesisOnly: true)
    }
    .padding(DS.Space.l)
}
