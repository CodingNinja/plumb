import SwiftUI

/// The role a custom mark plays for VoiceOver (X-02, DS-02). A custom view with a label and no trait reads as
/// "Unknown"; every shared mark says what it is.
public enum DSA11yRole: Sendable {
    /// A picture that carries meaning (a dot, a ring, a seal): VoiceOver says "<label>, image".
    case image
    /// A word or badge: VoiceOver reads the label as text.
    case text
    /// A header for what follows.
    case header

    var traits: AccessibilityTraits {
        switch self {
        case .image: .isImage
        case .text: .isStaticText
        case .header: .isHeader
        }
    }
}

public extension View {
    /// Makes this view one VoiceOver element with `label` and the trait of `role`, so it never reads as "Unknown".
    /// `hint` says what the mark means or what to do, in the words of its tooltip.
    func dsA11yGlyph(_ label: String, role: DSA11yRole = .image, hint: String? = nil) -> some View {
        accessibilityElement(children: .ignore)
            .accessibilityLabel(Text(verbatim: label))
            .accessibilityAddTraits(role.traits)
            .modifier(DSOptionalHint(hint: hint))
    }

    /// A glyph shown right beside its own word ("Drifting" next to the drifting dot) is decorative: hidden from
    /// VoiceOver so the word is read once, not twice (DS-01).
    func dsDecorative(_ isDecorative: Bool = true) -> some View {
        accessibilityHidden(isDecorative)
    }

    /// A row a person can select or open: one element that VoiceOver calls a button, and "selected" when it is.
    func dsA11yRow(_ label: String, value: String? = nil, isSelected: Bool = false) -> some View {
        accessibilityElement(children: .combine)
            .accessibilityLabel(Text(verbatim: label))
            .accessibilityValue(Text(verbatim: value ?? ""))
            .accessibilityAddTraits(isSelected ? [.isButton, .isSelected] : .isButton)
    }
}

private struct DSOptionalHint: ViewModifier {
    let hint: String?

    func body(content: Content) -> some View {
        if let hint, !hint.isEmpty {
            content.accessibilityHint(Text(verbatim: hint))
        } else {
            content
        }
    }
}
