import Foundation
import PlumbClient
import PlumbDesign

/// The sheets' words (table `ReaderSheets`). Every call site spells its key as a literal, so the catalog and the code
/// stay in step.
enum ReaderSheetText {
    static func kind(_ kind: DependencyKind) -> String {
        switch kind {
        case .symbol: String(localized: "verify.kind.symbol", table: "ReaderSheets", bundle: .module)
        case .literal: String(localized: "verify.kind.literal", table: "ReaderSheets", bundle: .module)
        default: String(localized: "verify.kind.file", table: "ReaderSheets", bundle: .module)
        }
    }

    static func tier(_ tier: RelationshipTier) -> String {
        switch tier {
        case .structural: String(localized: "verify.tier.structural", table: "ReaderSheets", bundle: .module)
        case .semantic: String(localized: "verify.tier.semantic", table: "ReaderSheets", bundle: .module)
        default: String(localized: "verify.tier.direct", table: "ReaderSheets", bundle: .module)
        }
    }

    /// The basis a tier is drawn with: direct dependencies are deterministic facts (solid), structural ones are
    /// heuristic (half), semantic ones are interpretation (hypothesis). See decisions/m6b-23-sheet-content.md.
    static func basis(_ tier: RelationshipTier) -> DSBasis {
        switch tier {
        case .structural: .inferred
        case .semantic: .hypothesis
        default: .observed
        }
    }

    /// The short hashes a dependency locks: one for a file, signature and body for a symbol, none for a literal.
    static func hashes(_ dependency: VerifyDependency) -> String? {
        if let signature = dependency.signatureHash, let body = dependency.bodyHash {
            let short = (String(signature.prefix(4)), String(body.prefix(4)))
            return String(localized: "verify.hash.symbol \(short.0) \(short.1)", table: "ReaderSheets", bundle: .module)
        }
        if let hash = dependency.hash {
            return String(hash.prefix(6)) + "…"
        }
        return nil
    }

    /// The warning's sentence: ours for the kinds this build knows, the daemon's deterministic text for any other.
    static func warning(_ warning: VerifyWarning) -> String {
        switch warning.kind {
        case .uncommittedChanges: String(localized: "verify.warning.uncommitted", table: "ReaderSheets", bundle: .module)
        case .notDefaultBranch: String(localized: "verify.warning.notDefaultBranch", table: "ReaderSheets", bundle: .module)
        case .missingDependency: String(localized: "verify.warning.missingDependency", table: "ReaderSheets", bundle: .module)
        default: warning.text
        }
    }
}
