import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport

/// A ReaderTextView in an offscreen window (TextKit lays out and draws only in a window), with a document installed
/// synchronously the way the main actor installs a prepared text.
@MainActor
final class TextKitHarness {
    let reader: ReaderTextView
    let window: NSWindow

    init(size: CGSize, extensions: RenderExtensions = .core, appearance: NSAppearance? = nil) {
        reader = ReaderTextView(frame: CGRect(origin: .zero, size: size), extensions: extensions)
        window = NSWindow(contentRect: CGRect(origin: CGPoint(x: -10000, y: -10000), size: size), styleMask: [.borderless], backing: .buffered, defer: false)
        window.isReleasedWhenClosed = false
        window.colorSpace = .sRGB
        if let appearance {
            window.appearance = appearance
            reader.appearance = appearance
        }
        window.contentView = reader
        reader.layoutSubtreeIfNeeded()
    }

    func close() {
        window.close()
    }

    func install(_ document: RenderDocument, context: RenderContext = .standard) throws {
        let prepared = try ReaderInstallableText.prepare(document, context: context, extensions: reader.extensions)
        try reader.install(prepared, document: document)
        settle()
    }

    /// Lays out and draws once, so fragments, attachment views and accessories exist.
    func settle() {
        reader.layoutSubtreeIfNeeded()
        reader.layoutViewport()
        window.displayIfNeeded()
        reader.displayIfNeeded()
    }

    var storage: NSTextStorage {
        reader.textContentStorage.textStorage ?? NSTextStorage()
    }

    /// The UTF-16 range of the first occurrence of `text` in the installed text.
    func range(of text: String) -> NSRange {
        (storage.string as NSString).range(of: text)
    }

    /// The layout fragment holding the first occurrence of `text`.
    func fragment(at text: String) -> NSTextLayoutFragment? {
        let found = range(of: text)
        guard found.location != NSNotFound, let range = reader.textRange(found.location ..< found.location) else {
            return nil
        }
        reader.textLayoutManager.ensureLayout(for: range)
        return reader.textLayoutManager.textLayoutFragment(for: range.location)
    }

    /// The fragment's frame in the reader text view's coordinates.
    func frameInTextView(_ fragment: NSTextLayoutFragment) -> CGRect {
        let origin = reader.nsTextView.textContainerOrigin
        return fragment.layoutFragmentFrame.offsetBy(dx: origin.x, dy: origin.y)
    }

    /// Every view under `root` of a type.
    static func descendants<T: NSView>(of root: NSView, as _: T.Type) -> [T] {
        root.subviews.flatMap { view -> [T] in
            (view as? T).map { [$0] + descendants(of: view, as: T.self) } ?? descendants(of: view, as: T.self)
        }
    }

    /// The reader drawn into a bitmap (sRGB).
    func bitmap() -> NSBitmapImageRep? {
        settle()
        guard let rep = reader.bitmapImageRepForCachingDisplay(in: reader.bounds) else {
            return nil
        }
        reader.cacheDisplay(in: reader.bounds, to: rep)
        return rep
    }
}

/// Colour helpers for pixel and token checks.
enum ReaderColors {
    /// "FCFBF8" -> (252, 251, 248).
    static func rgb(hex: String) -> (Int, Int, Int) {
        let value = Int(hex.prefix(6), radix: 16) ?? 0
        return ((value >> 16) & 0xFF, (value >> 8) & 0xFF, value & 0xFF)
    }

    static func row(_ token: String) -> DSColorTable.Row? {
        DSColorTable.rows.first { $0.token == token }
    }

    /// A colour resolved in an appearance, as 0...255 sRGB components.
    @MainActor static func resolved(_ color: NSColor, in appearance: NSAppearance) -> (Int, Int, Int) {
        var out = (0, 0, 0)
        appearance.performAsCurrentDrawingAppearance {
            if let srgb = color.usingColorSpace(.sRGB) {
                out = (Int((srgb.redComponent * 255).rounded()), Int((srgb.greenComponent * 255).rounded()), Int((srgb.blueComponent * 255).rounded()))
            }
        }
        return out
    }

    static func close(_ lhs: (Int, Int, Int), _ rhs: (Int, Int, Int), tolerance: Int = 2) -> Bool {
        abs(lhs.0 - rhs.0) <= tolerance && abs(lhs.1 - rhs.1) <= tolerance && abs(lhs.2 - rhs.2) <= tolerance
    }

    /// The pixel at a point in view coordinates (top-left origin, points) of a bitmap of that view.
    static func pixel(_ rep: NSBitmapImageRep, at point: CGPoint, viewSize: CGSize) -> (Int, Int, Int) {
        let scaleX = CGFloat(rep.pixelsWide) / viewSize.width
        let scaleY = CGFloat(rep.pixelsHigh) / viewSize.height
        let color = rep.colorAt(x: Int(point.x * scaleX), y: Int(point.y * scaleY))?.usingColorSpace(.sRGB)
        guard let color else {
            return (-1, -1, -1)
        }
        return (Int((color.redComponent * 255).rounded()), Int((color.greenComponent * 255).rounded()), Int((color.blueComponent * 255).rounded()))
    }
}
