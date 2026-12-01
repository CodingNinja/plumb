import AppKit
import SwiftUI

/// Who is reading (design/ideas.user-profiles.md): the answer to "How will you use Plumb?". A profile only sets
/// defaults (which view a page opens in, which words it uses); it never hides a feature. It is an app preference in
/// UserDefaults, never a plumbd setting, and it is read through `ProfileDefaults` only, so more profiles (or a
/// team-set default) are additive.
public enum UserProfile: String, CaseIterable, Identifiable, Sendable, Codable {
    /// "I'm a developer": repositories, branches, worktrees, findings.
    case developer
    /// "I'm not technical": product owners, designers, writers, managers. The default ("Not now" picks it too).
    case reader

    public var id: String { rawValue }

    /// The profile the app uses before the person has chosen one (likely Plumb's biggest group).
    public static let fallback: UserProfile = .reader

    /// The card's title: "I'm a developer", "I'm not technical".
    public var cardTitle: LocalizedStringResource {
        switch self {
        case .developer: ProfileText.string("profile.developer.cardTitle")
        case .reader: ProfileText.string("profile.reader.cardTitle")
        }
    }

    /// The short name the seal and Settings use: "Developer", "Reader".
    public var name: LocalizedStringResource {
        switch self {
        case .developer: ProfileText.string("profile.developer.name")
        case .reader: ProfileText.string("profile.reader.name")
        }
    }

    /// One line of what the profile changes, under the card's title.
    public var summary: LocalizedStringResource {
        switch self {
        case .developer: ProfileText.string("profile.developer.summary")
        case .reader: ProfileText.string("profile.reader.summary")
        }
    }

    /// The profile's glyph, used everywhere the profile shows (SF Symbols).
    public var symbolName: String {
        switch self {
        case .developer: "chevron.left.forwardslash.chevron.right"
        case .reader: "book.pages"
        }
    }

    /// The profile's tint: indigo for developer, teal for reader, each tuned so the glyph passes WCAG AA (4.5:1) on the
    /// window background in light, dark and Increase Contrast. Never the only signal: text and tooltips carry the
    /// meaning.
    public var tint: Color { Color(nsColor: nsTint) }

    var nsTint: NSColor {
        switch self {
        case .developer: Self.dynamic("profile.developer", light: 0x4A43C4, dark: 0xA19DFF, lightHigh: 0x342C9E, darkHigh: 0xC4C1FF)
        case .reader: Self.dynamic("profile.reader", light: 0x0B6B70, dark: 0x5CD3D6, lightHigh: 0x064F53, darkHigh: 0x93EFF1)
        }
    }

    /// The other starting profile: what "Always use …" and the second card point at.
    public var other: UserProfile {
        switch self {
        case .developer: .reader
        case .reader: .developer
        }
    }

    /// How the app words things for this profile (one catalogue, two registers).
    public var wordRegister: WordRegister {
        switch self {
        case .developer: .technical
        case .reader: .plain
        }
    }

    private static func dynamic(_ name: String, light: UInt32, dark: UInt32, lightHigh: UInt32, darkHigh: UInt32) -> NSColor {
        NSColor(name: NSColor.Name(name)) { appearance in
            let match = appearance.bestMatch(from: [
                .aqua, .darkAqua, .accessibilityHighContrastAqua, .accessibilityHighContrastDarkAqua,
            ])
            switch match {
            case .darkAqua: return rgb(dark)
            case .accessibilityHighContrastAqua: return rgb(lightHigh)
            case .accessibilityHighContrastDarkAqua: return rgb(darkHigh)
            default: return rgb(light)
            }
        }
    }

    private static func rgb(_ hex: UInt32) -> NSColor {
        NSColor(
            srgbRed: CGFloat((hex >> 16) & 0xFF) / 255, green: CGFloat((hex >> 8) & 0xFF) / 255,
            blue: CGFloat(hex & 0xFF) / 255, alpha: 1
        )
    }
}

/// The two registers of the one string catalogue (design/ideas.user-profiles.md, "Wording follows the profile"):
/// `technical` says repository, branch, worktree, findings; `plain` says project, version, copy you're working in,
/// things that may be out of date. A seam only: screens adopt it one by one, nothing is reworded app-wide yet.
public enum WordRegister: String, CaseIterable, Sendable {
    case technical, plain

    /// Picks the string for this register. Both strings are full catalogue keys, never concatenated.
    public func pick<T>(technical: T, plain: T) -> T {
        switch self {
        case .technical: technical
        case .plain: plain
        }
    }
}
