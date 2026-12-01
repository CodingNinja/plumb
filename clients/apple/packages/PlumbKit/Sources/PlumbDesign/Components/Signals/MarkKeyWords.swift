import Foundation

/// The words of the marks that keep theirs inside PlumbDesign, handed to the "What the marks mean" key
/// (PlumbShell `PlumbMark`) so it says exactly what the marks on the page say: one vocabulary, no second copy.
public extension DSBasis {
    /// "Observed", "Inferred", "Hypothesis", "Judged by you", "Agent says" (the plain register says "AI assistant says").
    var keyWord: String { BasisText.label(self) }

    /// The sentence the mark's tooltip says.
    var keyHelp: String { BasisText.explanation(self) }
}

public extension DSAuthority {
    /// "Source of truth", "Working notes", "Superseded": the label of the authority badge.
    var keyWord: String { BasisText.label(self) }
}
