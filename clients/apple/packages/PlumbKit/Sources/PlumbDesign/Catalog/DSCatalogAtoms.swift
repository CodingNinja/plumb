import SwiftUI

/// The M6b atoms: signals (freshness, severity, validity, evidence, claims) and the certainty grammar (basis, pills,
/// authority, glyph tiles, intent labels), every variant, from preview values.
struct DSCatalogAtoms: View {
    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xl) {
            DSCatalogSection("Signals") { signals }
            DSCatalogSection("Basis and authority") { basis }
        }
    }

    private var signals: some View {
        VStack(alignment: .leading, spacing: DS.Space.l) {
            DSCatalogRow("FreshnessRing: small, medium, large by band") {
                HStack(alignment: .center, spacing: DS.Space.l) {
                    ForEach(FreshnessRing.Size.allCases, id: \.self) { size in
                        ForEach(DSFreshnessBand.allCases, id: \.self) { band in
                            FreshnessRing(band, size: size, score: 57, animatesOnAppear: false)
                        }
                    }
                }
            }
            DSCatalogRow("FreshnessDot") {
                HStack(spacing: DS.Space.m) { ForEach(DSFreshnessBand.allCases, id: \.self) { FreshnessDot($0) } }
            }
            DSCatalogRow("SeverityGlyph and FindingDot") {
                HStack(spacing: DS.Space.m) {
                    ForEach(DSSeverity.allCases, id: \.self) { severity in
                        SeverityGlyph(severity)
                        FindingDot(severity)
                    }
                }
            }
            DSCatalogRow("ValidityMark (and AI-suspected)") {
                HStack(spacing: DS.Space.l) {
                    ForEach(DSValidity.allCases, id: \.self) { ValidityMark($0) }
                    ValidityMark(.suspectedInaccurate, signalIsAI: true)
                }
            }
            DSCatalogRow("EvidenceChip") {
                FlowLayout(spacing: DS.Space.s) {
                    ForEach(EvidenceKind.allCases, id: \.self) { kind in
                        EvidenceChip(kind, text: "\(kind.word) sample", action: {})
                    }
                    EvidenceChip(.anchor, text: "#event-order", changedSinceVerification: true, action: {})
                }
            }
            DSCatalogRow("ClaimMarker and ClaimMarkerStack") {
                HStack(spacing: DS.Space.l) {
                    ForEach(DSClaimState.allCases, id: \.self) { ClaimMarker($0) }
                    ClaimMarkerStack([.supported, .evidenceChanged, .contradicted, .unsupported, .aiUnchecked])
                }
            }
        }
    }

    private var basis: some View {
        VStack(alignment: .leading, spacing: DS.Space.l) {
            DSCatalogRow("DSBasisMark") {
                HStack(spacing: DS.Space.l) { ForEach(DSBasis.allCases, id: \.self) { DSBasisMark($0, showsLabel: true) } }
            }
            DSCatalogRow("DSHypothesisMark") {
                DSHypothesisMark(
                    model: DSPreviewValues.hypothesis.model,
                    promptVersion: DSPreviewValues.hypothesis.promptVersion,
                    date: DSPreviewValues.hypothesis.date
                )
            }
            DSCatalogRow("DSPill variants") {
                HStack(spacing: DS.Space.m) {
                    ForEach(DSPillVariant.allCases, id: \.self) { variant in
                        DSPill("Pill", symbol: DS.Symbol.Provenance.branch, variant: variant, tint: Color.ds.accent)
                    }
                    DSPill("Compact", variant: .outline, compact: true)
                }
            }
            DSCatalogRow("DSAuthorityBadge") {
                FlowLayout(spacing: DS.Space.s) {
                    ForEach(DSAuthority.allCases, id: \.self) { DSAuthorityBadge($0, successor: $0 == .superseded ? "ADR-7" : nil, openSuccessor: {}) }
                    DSAuthorityBadge(.current, inferred: true)
                }
            }
            DSCatalogRow("DSGlyphTile and DSIntentLabel") {
                HStack(spacing: DS.Space.l) {
                    DSGlyphTile(family: .reference, symbol: .architecture)
                    DSGlyphTile(family: .decision, symbol: .decision, size: .large)
                    DSIntentLabel(family: .guide, symbol: .guideSetup, title: "Guide")
                    DSIntentLabel(family: .exploration, symbol: .research, title: "Research", hypothesisOnly: true)
                }
            }
        }
    }
}
