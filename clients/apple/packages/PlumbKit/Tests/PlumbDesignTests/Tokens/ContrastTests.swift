import Foundation
@testable import PlumbDesign
import Testing

/// WCAG 2.x contrast of every pair APP_DESIGN §5.11 sets a target for, in light, dark and both Increase Contrast sets.
/// A pair below its target fails the test; the targets are never loosened here.
@Suite("Contrast (APP_DESIGN §5.11)")
struct ContrastTests {
    /// Relative luminance of an sRGB colour (WCAG 2.x).
    static func luminance(_ c: DSColorTable.RGBA) -> Double {
        func channel(_ v: Int) -> Double {
            let s = Double(v) / 255
            return s <= 0.03928 ? s / 12.92 : pow((s + 0.055) / 1.055, 2.4)
        }
        return 0.2126 * channel(c.red) + 0.7152 * channel(c.green) + 0.0722 * channel(c.blue)
    }

    /// Composites `fg` over an opaque `bg`.
    static func over(_ fg: DSColorTable.RGBA, _ bg: DSColorTable.RGBA) -> DSColorTable.RGBA {
        func mix(_ f: Int, _ b: Int) -> Int { Int((Double(f) * fg.alpha + Double(b) * (1 - fg.alpha)).rounded()) }
        return DSColorTable.RGBA(red: mix(fg.red, bg.red), green: mix(fg.green, bg.green), blue: mix(fg.blue, bg.blue), alpha: 1)
    }

    static func ratio(_ fg: DSColorTable.RGBA, _ bg: DSColorTable.RGBA) -> Double {
        let a = luminance(over(fg, bg)), b = luminance(bg)
        return (max(a, b) + 0.05) / (min(a, b) + 0.05)
    }

    static func color(_ token: String, _ variant: DSCSS.Variant) throws -> DSColorTable.RGBA {
        let row = try #require(DSColorTable.rows.first { $0.token == token }, "no token \(token)")
        return try #require(DSColorTable.parse(row.value(for: variant)))
    }

    /// Every pair that must reach `target`; returns the failures as readable lines.
    static func failures(_ foregrounds: [String], on backgrounds: [String], atLeast target: Double) throws -> [String] {
        var failed: [String] = []
        for variant in DSCSS.Variant.allCases {
            for bg in backgrounds {
                for fg in foregrounds {
                    let r = try ratio(color(fg, variant), color(bg, variant))
                    if r < target { failed.append("\(fg) on \(bg) (\(variant)): \(String(format: "%.2f", r)) < \(target)") }
                }
            }
        }
        return failed
    }

    static let surfaces = ["bg.window", "bg.content", "bg.reader", "bg.readerArchival", "bg.raised", "bg.sunken"]

    @Test func ratioMatchesKnownValues() throws {
        let black = try #require(DSColorTable.parse("000000")), white = try #require(DSColorTable.parse("FFFFFF"))
        #expect(abs(Self.ratio(black, white) - 21) < 0.001)
        #expect(abs(Self.ratio(white, white) - 1) < 0.001)
        // Alpha is composited over the surface first: 50% black on white is #808080 (3.95:1).
        let half = try #require(DSColorTable.parse("000000@50"))
        #expect(abs(Self.ratio(half, white) - 3.95) < 0.01)
    }

    @Test func readerBodyIsAtLeast7to1OnPaper() throws {
        #expect(try Self.failures(["reader.text"], on: ["bg.reader", "bg.readerArchival"], atLeast: 7).isEmpty)
        // The spec states 15.1:1 light and 13.6:1 dark.
        let light = try Self.ratio(Self.color("reader.text", .light), Self.color("bg.reader", .light))
        let dark = try Self.ratio(Self.color("reader.text", .dark), Self.color("bg.reader", .dark))
        #expect(light >= 15.0 && dark >= 13.5)
    }

    @Test func primaryAndSecondaryLabelsAreAtLeast4_5() throws {
        #expect(try Self.failures(["label.primary", "label.secondary"], on: ["bg.content", "bg.raised"], atLeast: 4.5).isEmpty)
    }

    @Test func tertiaryMetaIsAtLeast4_5OnContentRaisedAndArchivalPaper() throws {
        #expect(try Self.failures(["label.tertiary"], on: ["bg.content", "bg.raised", "bg.readerArchival"], atLeast: 4.5).isEmpty)
    }

    @Test func signalGlyphsAreAtLeast3to1OnEverySurface() throws {
        let signals = ["signal.ok", "signal.watch", "signal.act", "signal.urgent", "signal.low", "validity.verified", "temporal.historical", "hypothesis"]
        #expect(try Self.failures(signals, on: Self.surfaces, atLeast: 3).isEmpty)
    }

    @Test func syntaxTokensAreAtLeast4_5OnSunkenCode() throws {
        let tokens = ["syntax.keyword", "syntax.string", "syntax.number", "syntax.comment", "syntax.type", "syntax.function", "syntax.property"]
        #expect(try Self.failures(tokens, on: ["bg.sunken"], atLeast: 4.5).isEmpty)
    }
}
