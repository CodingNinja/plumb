import AppKit
import CoreGraphics
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import Testing

/// The card CalloutDecoration draws behind a callout: tint at 7% (12% in dark), the 3pt bar, radius 10, and the
/// slices of a card that spans several fragments.
@MainActor
@Suite("Callout decoration")
struct CalloutDecorationTests {
    static let width = 300
    static let height = 90

    private func fragment(blockID: String, range: Range<Int> = 0 ..< 10) -> DecorationFragment {
        let frame = CGRect(x: 0, y: 0, width: Double(Self.width), height: Double(Self.height))
        return DecorationFragment(
            blockID: blockID,
            blockKind: .callout,
            quoteDepth: 0,
            renderedRange: range,
            frame: frame,
            firstLine: CGRect(x: 0, y: 12, width: Double(Self.width), height: 24),
            gutter: CGRect(x: -28, y: 0, width: 28, height: Double(Self.height)),
            column: CGRect(x: 0, y: 0, width: Double(Self.width), height: Double(Self.height)),
            wideColumn: CGRect(x: -20, y: 0, width: Double(Self.width) + 40, height: Double(Self.height))
        )
    }

    /// Draws one fragment under an appearance and returns the RGBA bytes (top row first).
    private func draw(_ fragment: DecorationFragment, catalog: ExtrasCatalog, dark: Bool) -> [UInt8] {
        var bytes = [UInt8](repeating: 0, count: Self.width * Self.height * 4)
        bytes.withUnsafeMutableBytes { buffer in
            guard let context = CGContext(
                data: buffer.baseAddress, width: Self.width, height: Self.height, bitsPerComponent: 8, bytesPerRow: Self.width * 4,
                space: CGColorSpaceCreateDeviceRGB(), bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue
            ) else { return }
            // Fragment space is top-left origin, like the layout fragment's context.
            context.translateBy(x: 0, y: CGFloat(Self.height))
            context.scaleBy(x: 1, y: -1)
            let appearance = NSAppearance(named: dark ? .darkAqua : .aqua) ?? NSAppearance.currentDrawing()
            appearance.performAsCurrentDrawingAppearance {
                CalloutDecoration(catalog: catalog).draw(fragment, overlays: [], appearance: DSAppearance(), in: context)
            }
        }
        return bytes
    }

    private func alpha(_ bytes: [UInt8], x: Int, y: Int) -> Int {
        Int(bytes[(y * Self.width + x) * 4 + 3])
    }

    private func catalog(_ family: CalloutStyle.Family, gap: CGFloat = 14) -> (ExtrasCatalog, String) {
        let catalog = ExtrasCatalog()
        catalog.record(CalloutInfo(blockID: "b_1", style: CalloutStyle(family: family, rawType: family.rawValue), gap: gap))
        return (catalog, "b_1")
    }

    @Test func appliesOnlyToCalloutBlocks() {
        let (catalog, id) = catalog(.note)
        let decoration = CalloutDecoration(catalog: catalog)
        #expect(decoration.applies(to: fragment(blockID: id), overlays: []))
        #expect(!decoration.applies(to: fragment(blockID: "b_other"), overlays: []))
        #expect(decoration.layer == .background)
    }

    @Test func tintIsSevenPercentInLightAndTwelveInDark() {
        let (catalog, id) = catalog(.tip)
        let light = draw(fragment(blockID: id), catalog: catalog, dark: false)
        let dark = draw(fragment(blockID: id), catalog: catalog, dark: true)
        // 7% and 12% of 255, inside the card well right of the bar and away from the corners.
        #expect(abs(alpha(light, x: 150, y: 30) - 18) <= 2)
        #expect(abs(alpha(dark, x: 150, y: 30) - 31) <= 2)
    }

    @Test func barIsThreePointsOpaqueOnTheLeftEdge() {
        let (catalog, id) = catalog(.warning)
        let bytes = draw(fragment(blockID: id), catalog: catalog, dark: false)
        #expect(alpha(bytes, x: 1, y: 40) == 255)
        #expect(alpha(bytes, x: 2, y: 40) == 255)
        #expect(alpha(bytes, x: 5, y: 40) < 40)
    }

    @Test func eachFamilyDrawsItsOwnTintOnTheBar() {
        var bars: Set<[UInt8]> = []
        for family in CalloutStyle.Family.allCases {
            let (catalog, id) = catalog(family)
            let bytes = draw(fragment(blockID: id), catalog: catalog, dark: false)
            let offset = (40 * Self.width + 1) * 4
            bars.insert(Array(bytes[offset ..< offset + 3]))
        }
        #expect(bars.count == 5)
    }

    @Test func slicesRoundOnlyTheOuterCorners() {
        let path = CalloutDecoration.cardPath(CGRect(x: 0, y: 0, width: 100, height: 60), topRounded: true, bottomRounded: false)
        #expect(!path.contains(CGPoint(x: 0.5, y: 0.5)), "the top-left corner is rounded off")
        #expect(path.contains(CGPoint(x: 0.5, y: 59.5)), "the bottom-left corner is square")
        let both = CalloutDecoration.cardPath(CGRect(x: 0, y: 0, width: 100, height: 60), topRounded: true, bottomRounded: true)
        #expect(!both.contains(CGPoint(x: 99.5, y: 59.5)))
        #expect(CalloutDecoration.cornerRadius == 10)
    }

    @Test func lastSliceStopsBeforeTheBlockGap() {
        let (catalog, id) = catalog(.note, gap: 14)
        let document = ExtrasHostSnapshot(document: nil)
        catalog.setHost { document }
        let bytes = draw(fragment(blockID: id), catalog: catalog, dark: false)
        // Without a document every slice is square and continues: the card reaches the fragment's bottom.
        #expect(alpha(bytes, x: 150, y: Self.height - 2) > 0)
    }
}
