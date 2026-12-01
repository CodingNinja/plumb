import SwiftUI
#if os(macOS)
import AppKit
public typealias DSPlatformFont = NSFont
#else
import UIKit
public typealias DSPlatformFont = UIFont
#endif

/// Font design families (§5.3): SF Pro, New York, SF Mono.
public enum DSFontDesign: Sendable, Hashable { case sans, serif, mono }

/// The weights the type scale uses.
public enum DSFontWeight: Sendable, Hashable {
    case regular, medium, semibold

    #if os(macOS)
    var platform: NSFont.Weight {
        switch self {
        case .regular: .regular
        case .medium: .medium
        case .semibold: .semibold
        }
    }
    #else
    var platform: UIFont.Weight {
        switch self {
        case .regular: .regular
        case .medium: .medium
        case .semibold: .semibold
        }
    }
    #endif
}

/// Builds platform fonts (NSFont / UIFont) in the three design families.
enum DSPlatformFontFactory {
    static func font(size: CGFloat, weight: DSFontWeight, design: DSFontDesign, italic: Bool) -> DSPlatformFont {
        #if os(macOS)
        let base = NSFont.systemFont(ofSize: size, weight: weight.platform)
        switch design {
        case .sans where !italic:
            return base
        case .mono where !italic:
            return NSFont.monospacedSystemFont(ofSize: size, weight: weight.platform)
        default:
            let designed: NSFontDescriptor.SystemDesign = design == .serif ? .serif : (design == .mono ? .monospaced : .default)
            var descriptor = base.fontDescriptor.withDesign(designed) ?? base.fontDescriptor
            if italic { descriptor = descriptor.withSymbolicTraits(descriptor.symbolicTraits.union(.italic)) }
            return NSFont(descriptor: descriptor, size: size) ?? base
        }
        #else
        let base = UIFont.systemFont(ofSize: size, weight: weight.platform)
        switch design {
        case .sans where !italic:
            return base
        case .mono where !italic:
            return UIFont.monospacedSystemFont(ofSize: size, weight: weight.platform)
        default:
            let designed: UIFontDescriptor.SystemDesign = design == .serif ? .serif : (design == .mono ? .monospaced : .default)
            var descriptor = base.fontDescriptor.withDesign(designed) ?? base.fontDescriptor
            if italic { descriptor = descriptor.withSymbolicTraits(descriptor.symbolicTraits.union(.traitItalic)) ?? descriptor }
            return UIFont(descriptor: descriptor, size: size)
        }
        #endif
    }
}
